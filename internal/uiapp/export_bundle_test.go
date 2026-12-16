package uiapp

import (
	"bytes"
	"context"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/audit/bundle"
	"github.com/lukassto/zaslon/internal/uiapi"
)

const anchorPath = "/managed/audit-anchors.jsonl"

// bundleRig has a log of six calls, three of them denied, in the index. The
// anchor store is empty until a test anchors the log.
func bundleRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	log, err := audit.Open(r.b.deps.Paths.AuditFile)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		v := "allow"
		if i%2 == 0 {
			v = "deny"
		}
		if err := log.Append(audit.Entry{Version: 1, Event: "pre", Tool: "Bash", Verdict: v, Rule: "r.one", Session: audit.HashSession("s")}); err != nil {
			t.Fatal(err)
		}
	}
	r.b.Refresh(context.Background())
	r.b.deps.Paths.AnchorFile = anchorPath
	return r
}

// anchorAll stores a signed-less anchor of the whole log.
func (r *rig) anchorAll() {
	r.t.Helper()
	var head audit.Entry
	n := 0
	if _, err := audit.Scan(r.b.deps.Paths.AuditFile, func(e audit.Entry) { head, n = e, n+1 }); err != nil {
		r.t.Fatal(err)
	}
	cfg, _ := anchor.DefaultConfig()
	a, err := anchor.Make(cfg, anchor.Head{Count: n, Hash: head.Hash}, audit.Genesis, now, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	r.files.m[anchorPath] = append(a.Line(), '\n')
}

func reasonOf(err error) string {
	var e *uiapi.Error
	if asErr(err, &e) {
		s, _ := e.Details["reason"].(string)
		return s
	}
	return ""
}

func TestBundleExportIsPreparedAndVerifies(t *testing.T) {
	t.Parallel()
	r := bundleRig(t)
	r.anchorAll()
	ctx := context.Background()
	job, err := r.b.Export(ctx, uiapi.Query{"format": "bundle", "verdict": "deny"})
	if err != nil {
		t.Fatal(err)
	}
	if job.ContentType != "application/json" || job.Filename != "zaslon-audit-bundle.json" || job.Total != 3 || job.Rows != 3 || job.Truncated {
		t.Errorf("%+v", job)
	}
	var buf bytes.Buffer
	if err := job.Write(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	cfg, _ := bundle.DefaultConfig()
	res := bundle.Verify(cfg, buf.Bytes(), "")
	if !res.OK() || res.Info.Entries != 3 || res.Info.Omitted != 3 || res.Info.Trust != bundle.TrustUnsigned || !bytes.Contains(buf.Bytes(), []byte(`"zaslon_version":"9.9.9"`)) {
		t.Errorf("%v %+v", res.Problems, res.Info)
	}
}

func TestBundleExportNamesItsReasonToRefuse(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	q := uiapi.Query{"format": "bundle"}
	cases := []struct {
		name   string
		setup  func(*rig)
		q      uiapi.Query
		code   string
		reason string
	}{
		{"no managed directory", func(r *rig) { r.b.deps.Paths.AnchorFile = "" }, q, uiapi.CodeConflict, reasonNoStore},
		{"no anchor file", func(*rig) {}, q, uiapi.CodeConflict, reasonNoAnchor},
		{"damaged anchor file", func(r *rig) { r.files.m[anchorPath] = []byte("not an anchor\n") }, q, uiapi.CodeConflict, reasonAnchorsBad},
		{"nothing matches", func(r *rig) { r.anchorAll() }, uiapi.Query{"format": "bundle", "rule": "none"}, uiapi.CodeConflict, reasonNoEntries},
		{"newer than the anchor", func(r *rig) {
			r.anchorAll()
			log, _ := audit.Open(r.b.deps.Paths.AuditFile)
			_ = log.Append(audit.Entry{Version: 1, Event: "pre", Tool: "Bash", Verdict: "deny", Rule: "r.one"})
			r.b.Refresh(ctx)
		}, q, uiapi.CodeConflict, reasonUncovered},
	}
	for _, c := range cases {
		r := bundleRig(t)
		c.setup(r)
		_, err := r.b.Export(ctx, c.q)
		if code(err) != c.code || reasonOf(err) != c.reason {
			t.Errorf("%s: %v (reason %q)", c.name, err, reasonOf(err))
		}
	}
}

// TestBundleRefusalsMatchTheContract keeps the error body of a refusal valid.
func TestBundleRefusalsMatchTheContract(t *testing.T) {
	t.Parallel()
	r := bundleRig(t)
	_, err := r.b.Export(context.Background(), uiapi.Query{"format": "bundle"})
	r.validated(t, "Error", uiapi.Body(err))
}
