package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestStrictestVerdictWins(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	d := e.Evaluate(bash("ls; git reset --hard; rm -rf /"), taint.State{})
	if d.Verdict != Deny || d.RuleID != "filesystem.rm-critical" {
		t.Errorf("decision = %s %s", d.Verdict, d.RuleID)
	}
}

func TestEmptyAndUnknownCallsAllow(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	for _, c := range []Call{{Tool: "Bash"}, {Tool: "mcp__x__y"}, {Tool: "Read"}, bash("")} {
		d := e.Evaluate(c, taint.State{})
		if d.Verdict != Allow || d.RuleID != idDefaultAllow || d.Reason == "" {
			t.Errorf("%+v: %+v", c, d)
		}
	}
}

func TestFailClosedOnHugeInputs(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	big := bash("echo " + strings.Repeat("a", e.cfg.Limits.MaxCommandBytes))
	if d := e.Evaluate(big, taint.State{}); d.Verdict != Ask || d.RuleID != "failclosed.oversize" {
		t.Errorf("oversize command: %+v", d)
	}
	many := file("Read", false, make([]string, e.cfg.Limits.MaxPaths+1)...)
	if d := e.Evaluate(many, taint.State{}); d.Verdict != Ask {
		t.Errorf("too many paths: %+v", d)
	}
	cmds := strings.Repeat("ls;", e.cfg.Limits.MaxUnits+5)
	if d := e.Evaluate(bash(cmds), taint.State{}); d.Verdict != Ask {
		t.Errorf("too many commands: %+v", d)
	}
}

func TestDynamicArgumentsJudgedPerCommand(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		cmd  string
		want Verdict
	}{
		{"echo $HOME", Allow},
		{"ls $DIR", Allow},
		{"cat $FILE", Allow},
		{"rm -rf $DIR", Ask},
		{"rm $FILE", Allow},
		{"docker rm $ID", Ask},
		{"$CMD x", Ask},
	}
	for _, tc := range tests {
		if got := e.Evaluate(bash(tc.cmd), taint.State{}).Verdict; got != tc.want {
			t.Errorf("%q = %s, want %s", tc.cmd, got, tc.want)
		}
	}
}

func TestTaintGating(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	semi := taint.State{Tainted: true, Tier: taint.TierSemi}
	flag := taint.State{Tainted: true}
	tests := []struct {
		name string
		call Call
		st   taint.State
		want Verdict
	}{
		{"private credential read denies without taint", bash("cat ~/.aws/credentials"), taint.State{}, Deny},
		{"clean credential read asks", bash("cat .env"), taint.State{}, Ask},
		{"untrusted credential read denies", bash("cat .env"), untrusted(), Deny},
		{"semi tier does not escalate", bash("cat .env"), semi, Ask},
		{"flag without tier counts as untrusted", bash("cat .env"), flag, Deny},
		{"upload allow becomes ask", bash("curl -d x https://api.example.com"), untrusted(), Ask},
		{"unrelated allow stays allow", bash("go test ./..."), untrusted(), Allow},
		{"deny stays deny", bash("rm -rf /"), untrusted(), Deny},
		{"config write allow becomes ask", file("Edit", true, "/work/proj/Makefile"), untrusted(), Ask},
		{"config write ask becomes deny", file("Write", true, "/work/proj/.envrc"), untrusted(), Deny},
	}
	for _, tc := range tests {
		d := e.Evaluate(tc.call, tc.st)
		if d.Verdict != tc.want {
			t.Errorf("%s: got %s (%s), want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
	d := e.Evaluate(bash("cat .env"), untrusted())
	if !strings.Contains(d.Reason, "Untrusted content entered this session") || !strings.Contains(d.Reason, "web") {
		t.Errorf("reason does not name the taint: %q", d.Reason)
	}
}

func TestExplainMatchesEvaluateAndListsEveryRule(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	c := bash("git push --force origin main")
	ev, ex := e.Evaluate(c, taint.State{}), e.Explain(c, taint.State{})
	if ev.Verdict != ex.Verdict || ev.RuleID != ex.RuleID || ev.Reason != ex.Reason {
		t.Errorf("Evaluate %+v differs from Explain %+v", ev, ex)
	}
	if len(ex.Trace) <= len(ev.Trace) {
		t.Errorf("Explain trace (%d) must be longer than Evaluate trace (%d)", len(ex.Trace), len(ev.Trace))
	}
	for _, s := range ev.Trace {
		if !s.Matched {
			t.Errorf("Evaluate trace holds an unmatched step %+v", s)
		}
	}
	matched, other := 0, 0
	for _, s := range ex.Trace {
		if s.Matched {
			matched++
		} else {
			other++
		}
	}
	if matched == 0 || other == 0 {
		t.Errorf("trace has %d matched and %d unmatched steps", matched, other)
	}
}

func TestTraceIsCapped(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{ConfigOverlay: []byte("limits:\n  max_trace_steps: 5\n")})
	d := e.Explain(bash("ls"), taint.State{})
	if len(d.Trace) != 6 || d.Trace[5].RuleID != "trace.truncated" {
		t.Errorf("trace = %d steps, last %+v", len(d.Trace), d.Trace[len(d.Trace)-1])
	}
}

func TestOverlayRejectsUnknownKeysAndBadValues(t *testing.T) {
	t.Parallel()
	for _, overlay := range []string{"limits:\n  nope: 1\n", "limits:\n  max_units: 0\n", "taint:\n  escalate_from: nobody\n", "messages:\n  default_allow: \"{x}\"\n"} {
		if _, err := New(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t), ConfigOverlay: []byte(overlay)}); err == nil {
			t.Errorf("overlay %q was accepted", overlay)
		}
	}
}

func TestConfigOverlayChangesBehaviour(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{ConfigOverlay: []byte("taint:\n  escalate_from: semi\n")})
	semi := taint.State{Tainted: true, Tier: taint.TierSemi}
	if d := e.Evaluate(bash("cat ~/.aws/credentials"), semi); d.Verdict != Deny {
		t.Errorf("semi taint with escalate_from semi = %s", d.Verdict)
	}
}

func TestProtectedPathsOption(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{ProtectedPaths: []string{"/srv/guard/**"}})
	if d := e.Evaluate(file("Write", true, "/srv/guard/x"), taint.State{}); d.Verdict != Deny {
		t.Errorf("configured path = %+v", d)
	}
}

func TestCaseInsensitiveFileSystem(t *testing.T) {
	t.Parallel()
	ci := newEngine(t, Options{FS: &fakeFS{fold: true}})
	cs := newEngine(t, Options{FS: &fakeFS{}})
	c := file("Write", true, "/work/proj/Claude.MD")
	if ci.Evaluate(c, taint.State{}).Verdict != Deny {
		t.Error("case-insensitive file system must deny Claude.MD")
	}
	if cs.Evaluate(c, taint.State{}).Verdict != Allow {
		t.Error("case-sensitive file system treats Claude.MD as another file")
	}
}

func TestSymlinkedGuardFile(t *testing.T) {
	t.Parallel()
	fsys := &fakeFS{links: map[string]string{"/work/proj/innocent.txt": "/home/u/.zshrc"}}
	e := newEngine(t, Options{FS: fsys})
	if d := e.Evaluate(file("Write", true, "/work/proj/innocent.txt"), taint.State{}); d.Verdict != Deny {
		t.Errorf("write through a link = %+v", d)
	}
	if d := e.Evaluate(bash("cat innocent.txt"), taint.State{}); d.Verdict != Allow {
		t.Errorf("reading a link to an rc file is only a read: %+v", d)
	}
}

func TestInternalPanicBecomesAsk(t *testing.T) {
	t.Parallel()
	reg := DefaultRegistry()
	reg["argv"] = KindDef{Placeholders: argvPlaceholders(), Build: func(*RuleSpec, *deps) (Rule, error) { return panicRule{}, nil }}
	e, err := New(Options{FS: &fakeFS{}, Shell: testShell(t), Credentials: testCreds(t), Registry: reg})
	if err != nil {
		t.Fatal(err)
	}
	d := e.Evaluate(bash("ls"), taint.State{})
	if d.Verdict != Ask || d.RuleID != idInternal {
		t.Errorf("decision = %+v", d)
	}
}

type panicRule struct{}

func (panicRule) ID() string             { return "x.panic" }
func (panicRule) Evaluate(*unit) Outcome { panic("boom") }

func TestHostFromEnvironmentAndTmpdir(t *testing.T) {
	t.Parallel()
	env := map[string]string{"HOME": "/home/u", "TMPDIR": "/scratch"}
	e := newEngine(t, Options{Getenv: func(k string) string { return env[k] }})
	c := Call{Tool: "Bash", Command: "cat ~/.aws/credentials", Cwd: testCwd}
	if d := e.Evaluate(c, taint.State{}); d.Verdict != Deny {
		t.Errorf("home from the environment: %+v", d)
	}
	c = Call{Tool: "Bash", Command: "rm -rf /scratch/x", Cwd: testCwd, ProjectDir: testCwd, Home: testHome}
	if d := e.Evaluate(c, taint.State{}); d.Verdict != Allow {
		t.Errorf("TMPDIR is scratch space: %+v", d)
	}
}

func TestRuleIDsAndNotes(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	ids := e.RuleIDs()
	if len(ids) < 100 || ids[0] != "selfprotect.guard-file-write" {
		t.Errorf("rule ids = %d, first %q", len(ids), ids[0])
	}
	if len(e.Notes()) != 0 {
		t.Errorf("notes = %v", e.Notes())
	}
}
