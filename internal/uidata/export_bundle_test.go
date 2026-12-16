package uidata

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/audit/bundle"
)

// anchored fills the log with ten calls, anchors all of them and indexes them.
func anchored(t *testing.T) (*fixture, []anchor.Anchor) {
	t.Helper()
	f := newFixture(t)
	for i := range 10 {
		v := "allow"
		if i%3 == 0 {
			v = "deny"
		}
		f.add(audit.Entry{Tool: "Bash", Verdict: v, Rule: "r.one", Session: s1, Preview: "ls dir"})
	}
	f.refresh()
	var head audit.Entry
	if _, err := audit.Scan(f.audit, func(e audit.Entry) { head = e }); err != nil {
		t.Fatal(err)
	}
	acfg, err := anchor.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	a, err := anchor.Make(acfg, anchor.Head{Count: 10, Hash: head.Hash}, audit.Genesis, t0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return f, []anchor.Anchor{a}
}

func TestExportBundleHoldsTheFilteredEntriesAndVerifies(t *testing.T) {
	t.Parallel()
	f, anchors := anchored(t)
	raw, err := f.store.ExportBundle(context.Background(), Filter{Verdict: "deny", Text: "dir"}, anchors, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := bundle.DefaultConfig()
	res := bundle.Verify(cfg, raw, "")
	if !res.OK() || res.Info.Entries != 4 || res.Info.FirstIndex != 1 || res.Info.LastIndex != 10 || res.Info.Omitted != 6 {
		t.Fatalf("%v %+v", res.Problems, res.Info)
	}
	for _, want := range []string{`"verdict":"deny"`, `"zaslon_version":"9.9.9"`, `"text":"applied"`} {
		if !bytes.Contains(raw, []byte(want)) {
			t.Errorf("the bundle lacks %s", want)
		}
	}
	if bytes.Contains(raw, []byte(`"text":"dir"`)) {
		t.Error("the words of a text search are in the bundle")
	}
}

func TestExportBundleHonoursTheCap(t *testing.T) {
	t.Parallel()
	f, anchors := anchored(t)
	f.store.cfg.Export.MaxRows = 2
	raw, err := f.store.ExportBundle(context.Background(), Filter{}, anchors, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := bundle.DefaultConfig()
	if res := bundle.Verify(cfg, raw, ""); !res.OK() || res.Info.Entries != 2 || res.Info.FirstIndex != 9 {
		t.Errorf("the newest two entries: %v %+v", res.Problems, res.Info)
	}
}

func TestExportBundleRefusals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, anchors := anchored(t)
	if _, err := f.store.ExportBundle(ctx, Filter{Rule: "none"}, anchors, ""); !errors.Is(err, bundle.ErrNoEntries) {
		t.Errorf("nothing selected: %v", err)
	}
	if _, err := f.store.ExportBundle(ctx, Filter{}, nil, ""); !errors.Is(err, bundle.ErrNoAnchor) {
		t.Errorf("no anchor: %v", err)
	}
	f.add(audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "r.one", Session: s1})
	f.refresh()
	if _, err := f.store.ExportBundle(ctx, Filter{Verdict: "deny"}, anchors, ""); !errors.Is(err, bundle.ErrNoAnchor) {
		t.Errorf("an entry newer than the anchor: %v", err)
	}
}

func TestExportBundleNoticesAChangedLog(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, anchors := anchored(t)
	raw, err := os.ReadFile(f.audit)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.audit, []byte(strings.Replace(string(raw), `"verdict":"deny"`, `"verdict":"allow"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ExportBundle(ctx, Filter{}, anchors, ""); !errors.Is(err, ErrLogBroken) {
		t.Errorf("an edited log: %v", err)
	}
	// A log that is shorter than the index knows: the index is behind.
	f2, anchors2 := anchored(t)
	lines := strings.SplitAfter(readString(t, f2.audit), "\n")
	if err := os.WriteFile(f2.audit, []byte(strings.Join(lines[:9], "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f2.store.ExportBundle(ctx, Filter{}, anchors2, ""); !errors.Is(err, ErrIndexBehind) {
		t.Errorf("a cut log: %v", err)
	}
}

func readString(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
