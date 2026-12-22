package uiapp

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
)

type sink struct{ entries []audit.Entry }

func (s *sink) Append(e audit.Entry) error { s.entries = append(s.entries, e); return nil }

// grantRig adds the grant service to a rig, over folders that exist in a fake tree.
func grantRig(t *testing.T) (*rig, *sink) {
	t.Helper()
	r := newRig(t)
	gc, err := grant.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string][]string{
		"/home/u/work": {"a", "b"}, "/home/u/work/a": {".git"}, "/home/u/work/b": {".git"}, "/home/u/solo": {"x"},
		"/home/u/.claude": {"hooks"}, "/home/u": {"work", "solo", ".claude"},
	}
	out := &sink{}
	svc := app.GrantService{
		Config: gc, Store: grant.Open(r.files, "/state/grants.json", gc),
		Scope: grant.ScopeEnv{Home: "/home/u", IsDir: func(p string) bool { _, ok := dirs[p]; return ok }}, Audit: out, Msg: msg,
		Now: func() time.Time { return now }, By: "ui",
	}
	r.b.deps.Grants = &GrantsDeps{Service: svc, Home: "/home/u", Entries: func(d string) []string { return dirs[d] }}
	return r, out
}

func TestCheckGrantWordsEveryRefusalAsACode(t *testing.T) {
	t.Parallel()
	r, _ := grantRig(t)
	tests := []struct {
		name  string
		in    uiapi.GrantCheck
		scope string
		glob  string
		life  string
		ok    bool
	}{
		{"fine", uiapi.GrantCheck{Under: "~/solo", Globs: []string{"AGENTS.md"}}, "", "", "", true},
		{"settings folder", uiapi.GrantCheck{Under: "~/.claude", Globs: []string{"AGENTS.md"}}, "protected", "", "", false},
		{"home", uiapi.GrantCheck{Under: "~", Globs: []string{"AGENTS.md"}}, "home", "", "", false},
		{"missing", uiapi.GrantCheck{Under: "~/nope", Globs: []string{"a"}}, "missing", "", "", false},
		{"escape", uiapi.GrantCheck{Under: "~/work/../solo", Globs: []string{"a"}}, "escape", "", "", false},
		{"empty", uiapi.GrantCheck{Under: " ", Globs: []string{"a"}}, "empty", "", "", false},
		{"absolute glob", uiapi.GrantCheck{Under: "~/solo", Globs: []string{"/etc/x"}}, "", "relative", "", false},
		{"too long a lifetime", uiapi.GrantCheck{Under: "~/solo", Globs: []string{"a"}, ForSeconds: 30 * 24 * 3600}, "", "", "too_long", false},
		{"too short a lifetime", uiapi.GrantCheck{Under: "~/solo", Globs: []string{"a"}, ForSeconds: 5}, "", "", "too_short", false},
		{"forever needs no lifetime", uiapi.GrantCheck{Under: "~/solo", Globs: []string{"a"}, Forever: true, ForSeconds: 99999999}, "", "", "", true},
	}
	for _, tc := range tests {
		got, err := r.b.CheckGrant(context.Background(), tc.in)
		if err != nil {
			t.Fatal(err)
		}
		glob := ""
		if len(got.Globs) > 0 {
			glob = got.Globs[0].Reason
		}
		if got.Scope.Reason != tc.scope || glob != tc.glob || got.LifetimeReason != tc.life || got.OK != tc.ok {
			t.Errorf("%s: %+v", tc.name, got)
		}
		r.validated(t, "GrantCheckResult", got)
	}
	got, _ := r.b.CheckGrant(context.Background(), uiapi.GrantCheck{Under: "~/solo"})
	if got.GlobsIssue != "none" || got.OK {
		t.Errorf("no glob: %+v", got)
	}
}

func TestCheckGrantWarnsAboutBroadGlobsAndWideFolders(t *testing.T) {
	t.Parallel()
	r, _ := grantRig(t)
	got, _ := r.b.CheckGrant(context.Background(), uiapi.GrantCheck{Under: "~/work", Globs: []string{"AGENTS.md", "*.md", "**"}})
	if !got.OK || !slices.Equal(got.Broad, []string{"*.md", "**"}) {
		t.Errorf("broad globs warn and do not refuse: %+v", got)
	}
	if !got.Scope.Wide || got.Scope.Projects != 2 || got.Scope.Display != "~/work" {
		t.Errorf("a folder with two projects is wide: %+v", got.Scope)
	}
	if !slices.Equal(got.Lowers, []string{"config", "instructions"}) {
		t.Errorf("lowers = %v", got.Lowers)
	}
	only, _ := r.b.CheckGrant(context.Background(), uiapi.GrantCheck{Under: "~/solo", Globs: []string{".husky/*"}})
	if !slices.Equal(only.Lowers, []string{"config"}) || len(only.Broad) != 0 {
		t.Errorf("a hook glob lowers config files only: %+v", only)
	}
}

func TestAddGrantEnforcesTheServiceRules(t *testing.T) {
	t.Parallel()
	r, log := grantRig(t)
	ctx := context.Background()
	if _, err := r.b.AddGrant(ctx, actor(), uiapi.GrantAdd{Under: "~/.claude", Globs: []string{"AGENTS.md"}}); code(err) != uiapi.CodeRefused {
		t.Errorf("a protected folder: %v", err)
	}
	if _, err := r.b.AddGrant(ctx, actor(), uiapi.GrantAdd{Under: "~/solo", Globs: []string{"a"}, ForSeconds: 30 * 24 * 3600}); code(err) != uiapi.CodeBadRequest {
		t.Errorf("a lifetime beyond 7 days: %v", err)
	}
	if len(r.prover.asked) != 0 || len(log.entries) != 0 {
		t.Errorf("a refused request must not reach the proof or the log: %v %v", r.prover.asked, log.entries)
	}
	res, err := r.b.AddGrant(ctx, actor(), uiapi.GrantAdd{Under: "~/solo", Globs: []string{"AGENTS.md", ".husky/*"}, ForSeconds: 3600})
	if err != nil {
		t.Fatal(err)
	}
	g := res.Grant
	if len(g.ID) != 16 || g.Scope != "~/solo" || g.ScopeDir != "/home/u/solo" || g.Forever || g.TotalSeconds != 3600 || g.State != "active" {
		t.Errorf("%+v", g)
	}
	r.validated(t, "GrantResult", res)
	if len(r.prover.asked) != 1 {
		t.Errorf("presence asked %d times", len(r.prover.asked))
	}
	if len(log.entries) != 1 || log.entries[0].Reason != "created:"+g.ID || log.entries[0].ConfirmedBy != "ui" {
		t.Errorf("audit = %+v", log.entries)
	}
	declined := newDeclined(t)
	if _, err := declined.AddGrant(ctx, actor(), uiapi.GrantAdd{Under: "~/solo", Globs: []string{"a"}}); code(err) != uiapi.CodePresenceDenied {
		t.Errorf("declined presence: %v", err)
	}
}

// newDeclined is a backend whose person declines the proof.
func newDeclined(t *testing.T) *Backend {
	t.Helper()
	r, _ := grantRig(t)
	r.prover.err = uiapi.Fail(uiapi.CodePresenceDenied, "no")
	return r.b
}

func TestAddForeverGrantCannotSkipItsTwoQuestions(t *testing.T) {
	t.Parallel()
	r, _ := grantRig(t)
	ctx := context.Background()
	base := uiapi.GrantAdd{Under: "~/solo", Globs: []string{".husky/*"}, Forever: true}
	tests := []struct {
		name string
		mod  func(*uiapi.GrantAdd)
		ok   bool
	}{
		{"nothing confirmed", func(*uiapi.GrantAdd) {}, false},
		{"only the first yes", func(a *uiapi.GrantAdd) { a.ConfirmForever = true }, false},
		{"only the typed folder", func(a *uiapi.GrantAdd) { a.Confirm = "~/solo" }, false},
		{"another folder typed", func(a *uiapi.GrantAdd) { a.ConfirmForever, a.Confirm = true, "~/work" }, false},
		{"typed with a changed case", func(a *uiapi.GrantAdd) { a.ConfirmForever, a.Confirm = true, "~/Solo" }, false},
		{"both, folder as typed with ~", func(a *uiapi.GrantAdd) { a.ConfirmForever, a.Confirm = true, "~/solo" }, true},
	}
	for _, tc := range tests {
		in := base
		tc.mod(&in)
		res, err := r.b.AddGrant(ctx, actor(), in)
		if tc.ok != (err == nil) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if err == nil && (!res.Grant.Forever || res.Grant.Expires != "") {
			t.Errorf("%s: %+v", tc.name, res.Grant)
		}
		if err != nil && code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: code %s", tc.name, code(err))
		}
	}
	if len(r.prover.asked) != 1 {
		t.Errorf("a refused forever grant reached the proof: %v", r.prover.asked)
	}
	list, _ := r.b.Grants(ctx)
	if len(list.Items) != 1 {
		t.Errorf("only the confirmed grant exists: %+v", list.Items)
	}
}

func TestGrantsListSortsExtendsAndRevokes(t *testing.T) {
	t.Parallel()
	r, log := grantRig(t)
	ctx := context.Background()
	add := func(in uiapi.GrantAdd) uiapi.GrantItem {
		res, err := r.b.AddGrant(ctx, actor(), in)
		if err != nil {
			t.Fatal(err)
		}
		return res.Grant
	}
	long := add(uiapi.GrantAdd{Under: "~/solo", Globs: []string{"a"}, ForSeconds: 24 * 3600})
	forever := add(uiapi.GrantAdd{Under: "~/solo", Globs: []string{"b"}, Forever: true, ConfirmForever: true, Confirm: "~/solo"})
	short := add(uiapi.GrantAdd{Under: "~/work", Globs: []string{"c"}, ForSeconds: 600})
	list, err := r.b.Grants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "GrantList", list)
	got := []string{list.Items[0].ID, list.Items[1].ID, list.Items[2].ID}
	if want := []string{short.ID, long.ID, forever.ID}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want soonest end first and forever last: %v", got, want)
	}
	if list.Limits.DefaultSeconds != 7200 || list.Limits.MaxSeconds != 7*24*3600 || len(list.SuggestScopes) != 2 {
		t.Errorf("%+v", list.Limits)
	}
	if _, err := r.b.ExtendGrant(ctx, actor(), uiapi.GrantExtend{ID: forever.ID, AddSeconds: 3600}); code(err) != uiapi.CodeConflict {
		t.Errorf("extending a forever grant: %v", err)
	}
	ext, err := r.b.ExtendGrant(ctx, actor(), uiapi.GrantExtend{ID: short.ID[:7], AddSeconds: 3600})
	if err != nil || ext.Grant.ID != short.ID || ext.Grant.Expires != now.Add(70*time.Minute).Format(time.RFC3339) {
		t.Fatalf("%+v %v", ext, err)
	}
	if _, err := r.b.ExtendGrant(ctx, actor(), uiapi.GrantExtend{ID: long.ID, AddSeconds: 7 * 24 * 3600}); err != nil {
		t.Errorf("extend is capped, not refused: %v", err)
	}
	if _, err := r.b.ExtendGrant(ctx, actor(), uiapi.GrantExtend{ID: long.ID, AddSeconds: 3600}); code(err) != uiapi.CodeConflict {
		t.Errorf("at the cap: %v", err)
	}
	if _, err := r.b.RevokeGrant(ctx, actor(), "short"); code(err) != uiapi.CodeNotFound {
		t.Errorf("a prefix below the minimum: %v", err)
	}
	rev, err := r.b.RevokeGrant(ctx, actor(), long.ID[:7])
	if err != nil || rev.Revoked != long.ID {
		t.Fatalf("%+v %v", rev, err)
	}
	r.validated(t, "GrantRevoked", rev)
	reasons := make([]string, 0, len(log.entries))
	for _, e := range log.entries {
		reasons = append(reasons, e.Reason)
	}
	for _, want := range []string{"created:" + short.ID, "extended:" + short.ID, "revoked:" + long.ID} {
		if !slices.Contains(reasons, want) {
			t.Errorf("audit lacks %s: %v", want, reasons)
		}
	}
}

func TestExpiredGrantsAreListedApartAndACorruptFileIsReported(t *testing.T) {
	t.Parallel()
	r, _ := grantRig(t)
	ctx := context.Background()
	if _, err := r.b.AddGrant(ctx, actor(), uiapi.GrantAdd{Under: "~/solo", Globs: []string{"a"}, ForSeconds: 3600}); err != nil {
		t.Fatal(err)
	}
	svc := r.b.deps.Grants.Service
	later := now.Add(3 * time.Hour)
	svc.Now = func() time.Time { return later }
	r.b.deps.Grants.Service = svc
	list, _ := r.b.Grants(ctx)
	if len(list.Items) != 0 || len(list.Expired) != 1 || list.Expired[0].State != "expired" {
		t.Errorf("%+v", list)
	}
	r.files.m["/state/grants.json"] = []byte("{")
	list, _ = r.b.Grants(ctx)
	if list.Problem != "corrupt" || len(list.Items) != 0 {
		t.Errorf("%+v", list)
	}
	r.validated(t, "GrantList", list)
}

func TestGrantsAreUnavailableWithoutTheService(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := r.b.Grants(context.Background()); code(err) != uiapi.CodeUnavailable {
		t.Errorf("%v", err)
	}
}
