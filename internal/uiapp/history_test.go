package uiapp

import (
	"context"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestApprovalsCountLoweredCallsAndKeepAHistoryFromTheLog(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	live := r.addApproval()
	// An approval that expired in the file: Add clamps the lifetime, so the clock moves instead.
	old, err := r.store.Add(approval.NewApproval{Scope: approval.Scope{Kind: "rule", Value: "git.reset-hard"}, Shape: "Bash git clean -fd", Project: approval.Project{Path: "/work/p"}, TTL: time.Hour}, now.Add(-3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	r.seedAudit(
		// A release that was revoked before its time: not in the file, creation entry with its expiry.
		audit.Entry{Event: "release_create", Tool: "allow", Approval: "rel1", Reason: "release.dir.ui", Project: "/work/p", Preview: "expires 2026-12-13T18:00:00Z"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Approval: "rel1", Reason: "release.dir", Project: "/work/p"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Approval: "rel1", Reason: "release.dir", Project: "/work/p"},
		// A learned approval that was pruned: no expiry in its entry.
		audit.Entry{Event: "learn_apply", Tool: "learn", Approval: "lrn1", Reason: "learned", ConfirmedBy: "ui", Shape: "Bash pnpm install", Project: "/work/p"},
		// A typed approval that left no creation entry, only the calls it lowered.
		audit.Entry{Tool: "Bash", Verdict: "allow", Approval: "typ1", Shape: "Bash docker compose up", Project: "/work/q"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Approval: live.ID, Shape: live.Shape, Project: "/work/p"},
		// A classification is no approval and has no end.
		audit.Entry{Event: "learn_apply", Tool: "learn", Approval: "cls1", Reason: "tool-class", ConfirmedBy: "ui", Shape: "xy_run command"},
	)
	got, err := r.b.Approvals(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "ApprovalList", got)
	byID := map[string]uiapi.ApprovalHistoryItem{}
	for _, h := range got.History {
		byID[h.ID] = h
	}
	if _, ok := byID["cls1"]; ok {
		t.Error("a classification is in the history")
	}
	want := map[string]struct {
		kind, state, by, title string
		lowered                int
	}{
		"rel1": {"release", "revoked", "ui", "directory /work/p", 2},
		"lrn1": {"learned", "ended", "ui", "Bash pnpm install", 0},
		"typ1": {"typed", "ended", "", "Bash docker compose up", 1},
		old.ID: {"typed", "expired", "", "Bash git clean -fd", 0},
	}
	for id, w := range want {
		h, ok := byID[id]
		if !ok || h.Kind != w.kind || h.State != w.state || h.By != w.by || h.Title != w.title || h.Lowered != w.lowered {
			t.Errorf("%s: got %+v, want %+v", id, h, w)
		}
	}
	for _, it := range got.Items {
		if it.ID == live.ID && it.Lowered != 1 {
			t.Errorf("the live approval lowered %d calls, want 1", it.Lowered)
		}
	}
	if len(got.History) != len(want) {
		t.Errorf("history has %d rows: %+v", len(got.History), got.History)
	}
	if plain, _ := r.b.Approvals(context.Background(), false); len(plain.History) != 0 {
		t.Errorf("the plain list carries a history: %+v", plain.History)
	}
}

func TestRulesCarryLayerHitsAndTextOfTheirOwn(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.files.m[r.b.deps.Paths.PolicyFile] = []byte("version: 1\nrules:\n  - id: user.make-test\n    verdict: allow\n    commands: [make]\n    reason: Make targets are safe.\n    examples:\n      match: [make test]\n      not_match: [make clean]\n")
	r.seedAudit(
		audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "git.force-push-protected"},
		audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "git.force-push-protected"},
		audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "user.make-test"},
	)
	l, err := r.b.Rules(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "RuleList", l)
	by := map[string]uiapi.RuleInfo{}
	for _, x := range l.Rules {
		by[x.ID] = x
	}
	if g := by["git.force-push-protected"]; g.Layer != "embedded" || g.Hits != 2 {
		t.Errorf("embedded rule: %+v", g)
	}
	if u := by["user.make-test"]; u.Layer != "user" || u.Source != "user" || u.Hits != 1 || u.Summary != "Make targets are safe." {
		t.Errorf("user rule: %+v", u)
	}
	if !by["selfprotect.guard-file-write"].Locked || by["git.force-push-protected"].Locked {
		t.Errorf("locked flags: %+v %+v", by["selfprotect.guard-file-write"], by["git.force-push-protected"])
	}
	for id, wantYAML := range map[string]string{"git.force-push-protected": "id: git.force-push-protected", "user.make-test": "id: user.make-test"} {
		d, err := r.b.RuleDetail(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		r.validated(t, "RuleDetail", d)
		if len(d.YAML) < len(wantYAML) || d.YAML[:len(wantYAML)] != wantYAML || d.Reason == "" || len(d.Examples.Match) == 0 || len(d.Examples.NotMatch) == 0 || len(d.Tags) == 0 {
			t.Errorf("%s: %+v", id, d)
		}
	}
}
