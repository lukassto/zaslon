package app

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

type grantMem struct{ files map[string][]byte }

func (m *grantMem) ReadFile(n string) ([]byte, error) {
	b, ok := m.files[n]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (m *grantMem) WriteFile(n string, d []byte, _ fs.FileMode) error {
	m.files[n] = d
	return nil
}

type fakePrompter struct {
	tty     bool
	answers []string
	asked   []string
}

func (p *fakePrompter) Interactive() bool { return p.tty }

func (p *fakePrompter) Ask(q string) (string, bool) {
	p.asked = append(p.asked, q)
	if len(p.answers) == 0 {
		return "", false
	}
	a := p.answers[0]
	p.answers = p.answers[1:]
	return a, true
}

type grantRig struct {
	svc   GrantService
	gate  *GrantGate
	eng   *policy.Engine
	audit *fakeAudit
	now   time.Time
	mem   *grantMem
	uses  []GrantUse
}

func newGrantRig(t *testing.T) *grantRig {
	t.Helper()
	gc, err := grant.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	r := &grantRig{audit: &fakeAudit{}, now: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), mem: &grantMem{files: map[string][]byte{}}}
	store := grant.Open(r.mem, "/state/grants.json", gc)
	env := grant.ScopeEnv{Home: "/home/u", IsDir: func(p string) bool { return p == "/work/wt" || p == "/home/u" || p == "/home/u/.claude" }}
	r.svc = GrantService{Config: gc, Store: store, Scope: env, Audit: r.audit, Msg: msg, Now: func() time.Time { return r.now }}
	r.gate = &GrantGate{Config: gc, Source: store, Now: r.svc.Now, OnUse: func(u GrantUse) { r.uses = append(r.uses, u); r.svc.RecordUse(u) }}
	r.eng, err = policy.New(policy.Options{FS: bareFS{}, Home: "/home/u", Grants: r.gate})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fresh forgets what the gate read, like a new hook process.
func (r *grantRig) fresh() {
	r.gate = &GrantGate{Config: r.gate.Config, Source: r.gate.Source, Now: r.gate.Now, OnUse: r.gate.OnUse}
	r.eng, _ = policy.New(policy.Options{FS: bareFS{}, Home: "/home/u", Grants: r.gate})
}

func (r *grantRig) verdict(tool, path string, st taint.State) policy.Decision {
	return r.eng.Evaluate(policy.Call{Tool: tool, Paths: []string{path}, Write: true, Cwd: "/work/wt/p", ProjectDir: "/work/wt/p", Home: "/home/u"}, st)
}

func (r *grantRig) bash(cmd string) policy.Decision {
	return r.eng.Evaluate(policy.Call{Tool: "Bash", Command: cmd, Cwd: "/work/wt/p", ProjectDir: "/work/wt/p", Home: "/home/u"}, taint.State{})
}

func (r *grantRig) grant(t *testing.T, req PathGrantRequest) grant.Grant {
	t.Helper()
	plan, err := r.svc.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	g, err := r.svc.Commit(plan)
	if err != nil {
		t.Fatal(err)
	}
	r.fresh()
	return g
}

const (
	huskyHook  = "/work/wt/p/.husky/pre-commit"
	agentsFile = "/work/wt/p/AGENTS.md"
)

func TestGrantLowersOnlyCoveredWritesInScopeAndTime(t *testing.T) {
	r := newGrantRig(t)
	if d := r.verdict("Write", huskyHook, taint.State{}); d.Verdict != policy.Ask {
		t.Fatalf("without a grant: %s %s", d.Verdict, d.RuleID)
	}
	if d := r.verdict("Edit", agentsFile, taint.State{}); d.Verdict != policy.Deny {
		t.Fatalf("without a grant: %s %s", d.Verdict, d.RuleID)
	}
	g := r.grant(t, PathGrantRequest{Under: "/work/wt", Globs: []string{"AGENTS.md", ".husky/*"}})

	tests := []struct {
		name string
		got  policy.Decision
		want policy.Verdict
	}{
		{"hook", r.verdict("Write", huskyHook, taint.State{}), policy.Allow},
		{"instruction file", r.verdict("Edit", agentsFile, taint.State{}), policy.Allow},
		{"instruction file by sed", r.bash("sed -i 's/a/b/' AGENTS.md"), policy.Allow},
		{"outside the scope", r.verdict("Edit", "/work/other/AGENTS.md", taint.State{}), policy.Deny},
		{"a glob that was not granted", r.verdict("Write", "/work/wt/p/.envrc", taint.State{}), policy.Ask},
		{"host settings in the scope", r.verdict("Write", "/work/wt/p/.claude/settings.json", taint.State{}), policy.Deny},
		{"git hook in the scope", r.verdict("Write", "/work/wt/p/.git/hooks/pre-commit", taint.State{}), policy.Deny},
		{"tainted session", r.verdict("Write", huskyHook, untrustedState()), policy.Deny},
	}
	for _, tc := range tests {
		if tc.got.Verdict != tc.want {
			t.Errorf("%s: %s by %s, want %s", tc.name, tc.got.Verdict, tc.got.RuleID, tc.want)
		}
	}
	if len(r.uses) == 0 || r.uses[0].Grant != g.ID {
		t.Fatalf("uses: %+v", r.uses)
	}
	var used bool
	for _, e := range r.audit.entries {
		if e.Event == "grant" && strings.HasPrefix(e.Reason, "used:"+g.ID) && e.Rule != "" && e.InputSHA256 != "" {
			used = true
		}
		if strings.Contains(e.Preview+e.Shape+e.Reason, "AGENTS") || strings.Contains(e.Preview+e.Shape, "/work") {
			t.Errorf("an audit entry holds content: %+v", e)
		}
	}
	if !used {
		t.Errorf("no used entry: %+v", r.audit.entries)
	}

	r.now = r.now.Add(3 * time.Hour)
	r.fresh()
	if d := r.verdict("Write", huskyHook, taint.State{}); d.Verdict != policy.Ask {
		t.Errorf("after expiry: %s", d.Verdict)
	}
}

func TestGrantEndsWithRevoke(t *testing.T) {
	r := newGrantRig(t)
	g := r.grant(t, PathGrantRequest{Under: "/work/wt", Globs: []string{".husky/*"}})
	if d := r.verdict("Write", huskyHook, taint.State{}); d.Verdict != policy.Allow {
		t.Fatalf("with the grant: %s", d.Verdict)
	}
	if _, err := r.svc.Revoke(g.ID); err != nil {
		t.Fatal(err)
	}
	r.fresh()
	if d := r.verdict("Write", huskyHook, taint.State{}); d.Verdict != policy.Ask {
		t.Errorf("after revoke: %s", d.Verdict)
	}
	if last := r.audit.entries[len(r.audit.entries)-1]; last.Reason != "revoked:"+g.ID {
		t.Errorf("last audit entry %+v", last)
	}
}

func TestGlobCoversOtherRulesNoMore(t *testing.T) {
	r := newGrantRig(t)
	r.grant(t, PathGrantRequest{Under: "/work/wt", Globs: []string{"**"}})
	plain := newGrantRig(t)
	for _, p := range []string{"/work/wt/p/.env", "/work/wt/p/.git/hooks/pre-push", "/work/wt/p/.claude/settings.local.json", "/work/wt/p/.zaslon/policy.yml", "/work/wt/p/.aws/credentials"} {
		got, want := r.verdict("Write", p, taint.State{}), plain.verdict("Write", p, taint.State{})
		if got.Verdict != want.Verdict || got.RuleID != want.RuleID {
			t.Errorf("%s: %s by %s with a ** grant, %s by %s without", p, got.Verdict, got.RuleID, want.Verdict, want.RuleID)
		}
	}
}

func TestAgentRunGrantCommandIsDenied(t *testing.T) {
	r := newGrantRig(t)
	for _, cmd := range []string{
		"zaslon grant add AGENTS.md --under /work/wt --for 2h",
		"zaslon grant list",
		"zaslon grant revoke ab12cd34",
		"zaslon $(echo grant) add docs/*.md --under /work/wt",
		"sh -c \"$X grant add docs/*.md --under /work/wt\"",
		"python3 -c \"import subprocess; subprocess.run(['zaslon','grant','add','x','--under','/work/wt','--forever'])\"",
	} {
		if d := r.bash(cmd); d.Verdict != policy.Deny {
			t.Errorf("%s: %s by %s", cmd, d.Verdict, d.RuleID)
		}
	}
	if d := r.verdict("Write", "/state/grants.json", taint.State{}); d.Verdict != policy.Deny {
		t.Errorf("a write to the grants file: %s", d.Verdict)
	}
}

func TestCorruptGrantsFileMeansNoGrants(t *testing.T) {
	r := newGrantRig(t)
	r.grant(t, PathGrantRequest{Under: "/work/wt", Globs: []string{".husky/*"}})
	r.mem.files["/state/grants.json"] = []byte(strings.Replace(string(r.mem.files["/state/grants.json"]), `"/work/wt"`, `"/work"`, 1))
	var reported error
	r.fresh()
	r.gate.OnError = func(err error) { reported = err }
	if d := r.verdict("Write", huskyHook, taint.State{}); d.Verdict != policy.Ask {
		t.Errorf("tampered file: %s", d.Verdict)
	}
	if !errors.Is(reported, grant.ErrCorrupt) {
		t.Errorf("reported %v", reported)
	}
}

func TestPrepareRefusesProtectedScopes(t *testing.T) {
	r := newGrantRig(t)
	for _, under := range []string{"/home/u", "/", "/home/u/.claude", "/work/wt/../x", "relative", "/nope"} {
		if _, err := r.svc.Prepare(PathGrantRequest{Under: under, Globs: []string{"a"}}); err == nil {
			t.Errorf("scope %q was accepted", under)
		}
	}
	if _, err := r.svc.Prepare(PathGrantRequest{Under: "/work/wt", Globs: []string{"/etc/x"}}); err == nil {
		t.Error("an absolute glob was accepted")
	}
	if _, err := r.svc.Prepare(PathGrantRequest{Under: "/work/wt", Globs: []string{"a"}, TTL: 30 * 24 * time.Hour}); err == nil {
		t.Error("a lifetime above the maximum was accepted without --forever")
	}
}

func TestForeverNeedsTwoAnswersOnATerminal(t *testing.T) {
	r := newGrantRig(t)
	req := PathGrantRequest{Under: "/work/wt", Globs: []string{".husky/*"}, Forever: true}
	plan, err := r.svc.Prepare(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Commit(plan); !errors.Is(err, ErrGrantNotConfirmed) {
		t.Fatalf("an unconfirmed forever plan was stored: %v", err)
	}
	tests := []struct {
		name string
		p    Prompter
		want error
	}{
		{"nil prompter", nil, ErrGrantNeedsTerminal},
		{"no terminal even with yes answers", &fakePrompter{answers: []string{"yes", "/work/wt"}}, ErrGrantNeedsTerminal},
		{"first answer no", &fakePrompter{tty: true, answers: []string{"n", "/work/wt"}}, ErrGrantNotConfirmed},
		{"second answer is the word", &fakePrompter{tty: true, answers: []string{"y", "forever"}}, ErrGrantNotConfirmed},
		{"second answer is another path", &fakePrompter{tty: true, answers: []string{"y", "/work"}}, ErrGrantNotConfirmed},
		{"no second answer", &fakePrompter{tty: true, answers: []string{"y"}}, ErrGrantNotConfirmed},
		{"both answers", &fakePrompter{tty: true, answers: []string{"YES", "/work/wt"}}, nil},
	}
	for _, tc := range tests {
		confirmed, err := r.svc.ConfirmForever(plan, tc.p)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
			continue
		}
		if tc.want == nil {
			g, err := r.svc.Commit(confirmed)
			if err != nil || !g.Forever || g.Expires != "" {
				t.Errorf("%s: %+v %v", tc.name, g, err)
			}
			if p := tc.p.(*fakePrompter); len(p.asked) != 2 {
				t.Errorf("%s: asked %d questions", tc.name, len(p.asked))
			}
		}
	}
	// A plan that is not forever needs no questions.
	short, _ := r.svc.Prepare(PathGrantRequest{Under: "/work/wt", Globs: []string{"a"}})
	if _, err := r.svc.ConfirmForever(short, nil); err != nil {
		t.Errorf("a timed grant was asked about: %v", err)
	}
}

func untrustedState() taint.State {
	return taint.State{Tainted: true, Tier: taint.TierUntrusted, Sources: []taint.Source{{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}}}
}
