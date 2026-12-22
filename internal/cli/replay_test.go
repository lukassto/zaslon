package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/replay"
	"github.com/lukassto/zaslon/internal/taint"
)

// replayLine is one Claude Code tool call line.
func replayLine(id, tool, input string) string {
	return `{"sessionId":"s","cwd":"/Users/dev/proj","timestamp":"2026-11-30T10:00:00Z","message":{"content":[{"type":"tool_use","id":"` +
		id + `","name":"` + tool + `","input":` + input + `}]}}` + "\n"
}

func replayResult(id, text string) string {
	return `{"sessionId":"s","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"` + text + `"}]}}` + "\n"
}

// replayHarness runs against the real file system below the harness root,
// because replay streams files.
func replayHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.env.FS = osfs.FS{}
	dir := filepath.Join(h.root, "home", ".claude", "projects", "p")
	writeReal(t, filepath.Join(dir, "s.jsonl"),
		replayLine("a", "Bash", `{"command":"ls /Users/dev/proj"}`)+
			replayLine("b", "Bash", `{"command":"cat ~/.aws/credentials"}`)+
			replayLine("c", "WebFetch", `{"url":"https://example.com"}`)+
			replayResult("c", "page")+
			replayLine("d", "Bash", `{"command":"git push origin main"}`))
	h.judge.decide = func(c policy.Call, _ taint.State) policy.Decision {
		switch {
		case strings.Contains(c.Command, ".aws"):
			return policy.Decision{Verdict: policy.Deny, RuleID: "secrets.cloud"}
		case strings.Contains(c.Command, "git push"):
			return policy.Decision{Verdict: policy.Ask, RuleID: "git.push"}
		}
		return policy.Decision{Verdict: policy.Allow}
	}
	return h, dir
}

func TestReplayTable(t *testing.T) {
	t.Parallel()
	h, _ := replayHarness(t)
	if code := h.run("replay"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(),
		"replayed 4 calls in 1 sessions", "2 allowed, 1 asked, 1 denied",
		"secrets.cloud", "Bash: cat ~/.aws/credentials", "Bash: git push origin main", "would have been stopped")
	h.mustNotContain("stdout", h.out.String(), "/Users/dev")
}

func TestReplayTaintReachesTheJudge(t *testing.T) {
	t.Parallel()
	h, _ := replayHarness(t)
	h.run("replay")
	last := h.judge.states[len(h.judge.states)-1]
	first := h.judge.states[0]
	if first.Tainted || !last.Tainted {
		t.Fatalf("taint must rise after the web page: first %+v last %+v", first, last)
	}
}

func TestReplayJSON(t *testing.T) {
	t.Parallel()
	h, _ := replayHarness(t)
	if code := h.run("replay", "--format", "json", "--top", "1"); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var r replay.Report
	if err := json.Unmarshal(h.out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Calls != 4 || r.Verdicts.Deny != 1 || len(r.TopAsked) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestReplayFlagErrors(t *testing.T) {
	t.Parallel()
	h, _ := replayHarness(t)
	tests := [][]string{
		{"replay", "--format", "xml"},
		{"replay", "--agent", "gemini"},
		{"replay", "--since", "soon"},
		{"replay", "--top", "-1"},
		{"replay", "extra"},
		{"replay", "--bogus"},
	}
	for _, args := range tests {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if code := h.run("replay", "--path", filepath.Join(h.root, "nowhere")); code != ExitFail {
		t.Errorf("missing path: exit %d", code)
	}
	if code := h.run("replay", "--agent", "codex"); code != ExitFail {
		t.Errorf("no codex files: exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no transcript files")
}

func TestReplayNeedsStreamingFS(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("replay"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "cannot stream")
}

func TestReplayCompare(t *testing.T) {
	t.Parallel()
	h, dir := replayHarness(t)
	rules := filepath.Join(h.root, "rules")
	writeReal(t, filepath.Join(rules, "policy.yml"), "version: 1\n")
	strict := &fakeJudge{decide: func(c policy.Call, _ taint.State) policy.Decision {
		if strings.HasPrefix(c.Command, "ls") {
			return policy.Decision{Verdict: policy.Ask, RuleID: "new.ls"}
		}
		return policy.Decision{Verdict: policy.Allow}
	}}
	var userPolicies []string
	h.env.Engine = func(in EngineInput) (app.Judge, error) {
		userPolicies = append(userPolicies, in.UserPolicy)
		if strings.HasPrefix(in.UserPolicy, rules) {
			return strict, nil
		}
		return h.judge, nil
	}
	if code := h.run("replay", "--path", dir, "--compare", rules); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "compared policy", "allow -> ask", "new.ls")
	if len(userPolicies) != 2 || userPolicies[1] != filepath.Join(rules, "policy.yml") {
		t.Fatalf("user policies %v", userPolicies)
	}
	if code := h.run("replay", "--path", dir, "--compare", filepath.Join(h.root, "nope")); code != ExitFail {
		t.Errorf("missing rules dir: exit %d", code)
	}
}

func TestReplayWritesNothing(t *testing.T) {
	t.Parallel()
	h, _ := replayHarness(t)
	before := len(h.fs.files)
	h.run("replay")
	if len(h.fs.files) != before || h.fs.writes != 0 {
		t.Fatalf("replay wrote state: %d files", len(h.fs.files)-before)
	}
}

func TestMemTaint(t *testing.T) {
	t.Parallel()
	m := &memTaint{max: 1}
	_ = m.Mark("s", taint.Source{Kind: "web", Ref: "a", Tier: taint.TierSemi})
	_ = m.Mark("s", taint.Source{Kind: "web", Ref: "a", Tier: taint.TierUntrusted})
	_ = m.Mark("s", taint.Source{Kind: "web", Ref: "b", Tier: taint.TierUntrusted})
	_ = m.Mark("s", taint.Source{Kind: "web", Ref: "c", Tier: taint.TierTrusted})
	st, _ := m.Get("s")
	if !st.Tainted || st.Tier != taint.TierUntrusted || len(st.Sources) != 1 || st.Sources[0].Tier != taint.TierUntrusted {
		t.Fatalf("%+v", st)
	}
}

// TestReplayHonoursAgentHomeVariables: CLAUDE_CONFIG_DIR and CODEX_HOME move
// the default transcript roots, and a relative value is ignored.
func TestReplayHonoursAgentHomeVariables(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.FS = osfs.FS{}
	cfgDir := filepath.Join(h.root, "elsewhere", "claude")
	writeReal(t, filepath.Join(cfgDir, "projects", "p", "s.jsonl"), replayLine("a", "Bash", `{"command":"ls /Users/dev/proj"}`))
	h.vars["CLAUDE_CONFIG_DIR"] = cfgDir
	h.vars["CODEX_HOME"] = "relative/codex"
	if code := h.run("replay", "--agent", "claude"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "replayed 1 calls")
	rc, err := replay.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	got := replayRootOverrides(rc, func(k string) string { return h.vars[k] })
	if len(got) != 1 || got["claude"] != filepath.Join(cfgDir, "projects") {
		t.Errorf("overrides = %v", got)
	}
}
