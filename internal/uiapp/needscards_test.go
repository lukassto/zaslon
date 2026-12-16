package uiapp

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// seedAudit appends entries to the log of the rig and brings the index up to date.
func (r *rig) seedAudit(entries ...audit.Entry) {
	r.t.Helper()
	l, err := audit.Open(r.b.deps.Paths.AuditFile)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, e := range entries {
		if e.Version == 0 {
			e.Version = 1
		}
		if e.Event == "" {
			e.Event = "pre"
		}
		if err := l.Append(e); err != nil {
			r.t.Fatal(err)
		}
	}
	if _, err := r.b.deps.Index.Refresh(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

const classList = `{"schema":1,"suggestions":[
{"id":"s1","rule":"git.reset-hard","pack":"git","shape":"Bash git reset --hard <arg>","project":"/work/p","tool":"Bash","runs":4,"distinct_days":3,"first_seen":"2026-11-20T09:00:00Z","last_seen":"2026-12-13T08:00:00Z","suggested_lifetime_seconds":1209600,"reason":"ran 4 times","why_suggested":{"text":"t","min_runs":3,"min_distinct_days":2,"window_days":30}},
{"id":"s2","rule":"zaslon.unknown-tool","pack":"","shape":"xy_run command","project":"","tool":"xy_run","runs":5,"distinct_days":2,"first_seen":"2026-12-01T09:00:00Z","last_seen":"2026-12-12T08:00:00Z","suggested_lifetime_seconds":0,"classify":"cmd","reason":"ran 5 times","why_suggested":{"text":"t","min_runs":3,"min_distinct_days":2,"window_days":30}}],
"dismissed":[],"approvals":[]}`

func TestNeedsYouCardsCarryEvidenceAndWording(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.run.reply = func(c Cmd) (Result, error) {
		switch {
		case slices.Contains(c.Args, "--list"):
			return Result{Stdout: []byte(classList)}, nil
		case slices.Contains(c.Args, "doctor"):
			return Result{Stdout: []byte(`{"results":[{"id":"host.popup","status":"warn","detail":"zaslon-popup is not running: asks fall back to the host prompt, which is a very long sentence.","fix":"zaslon popup"},{"id":"host.hook","status":"ok","detail":"fine","fix":""}]}`)}, nil
		}
		return Result{Stdout: []byte(`{}`)}, nil
	}
	rel, err := r.store.AddRelease(approval.NewRelease{Release: approval.Release{Dir: "/work/p"}, TTL: 30 * time.Minute}, now)
	if err != nil {
		t.Fatal(err)
	}
	sus := r.addApproval()
	if err := r.store.Suspend(sus.ID, approval.Suspension{At: now.Format(time.RFC3339), Signal: approval.SignalOutsideProject}); err != nil {
		t.Fatal(err)
	}
	r.seedAudit(
		audit.Entry{Tool: "Bash", Verdict: "allow", Session: "sess-1", Project: "/work/p", Tainted: true},
		audit.Entry{Tool: "Bash", Verdict: "allow", Session: "sess-1", Project: "/work/p", Approval: sus.ID, Shape: sus.Shape},
	)
	n, err := r.b.NeedsYou(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "NeedsYou", n)
	byKind := map[string]int{}
	for _, it := range n.Items {
		byKind[it.Kind]++
		if len(it.Evidence) < 3 || it.Title == "" || it.Dismiss == "" || it.Sample == "" {
			t.Errorf("%s card is thin: %+v", it.Kind, it)
		}
		if slices.Contains(it.Actions, "approve") && it.Approve == "" {
			t.Errorf("%s card offers Approve without saying what it does", it.Kind)
		}
		if strings.Contains(it.Title, "[missing") || strings.Contains(strings.Join(rowsText(it), " "), "[missing") {
			t.Errorf("%s card has a missing message: %+v", it.Kind, it)
		}
	}
	for _, kind := range []string{"probation_result", "release_expiring", "taint", "learn_suggestion", "tool_classification", "health"} {
		if byKind[kind] != 1 {
			t.Errorf("want one %s card, got %d (%v)", kind, byKind[kind], byKind)
		}
	}
	for _, it := range n.Items {
		switch it.Kind {
		case "tool_classification":
			if it.Title != `Tool "xy_run" was allowed 5 times and has a command field` || !strings.Contains(it.Approve, "like Bash") {
				t.Errorf("class card: %+v", it)
			}
		case "probation_result":
			if !strings.Contains(strings.Join(rowsText(it), " "), "1 calls lowered") || !strings.Contains(it.Evidence[3].Value, "project other than") {
				t.Errorf("probation card: %+v", it)
			}
		case "release_expiring":
			if !strings.HasPrefix(it.Title, "directory /work/p ends in 30 min") || it.ID != "release:"+rel.ID {
				t.Errorf("expiring card: %+v", it)
			}
		case "health":
			if len([]rune(it.Title)) > len("host.popup: ")+titleMax {
				t.Errorf("health title is not cut: %q", it.Title)
			}
		}
	}
}

const titleMax = 60

func rowsText(it uiapi.NeedItem) []string {
	out := make([]string, 0, len(it.Evidence))
	for _, e := range it.Evidence {
		out = append(out, e.Value)
	}
	return out
}
