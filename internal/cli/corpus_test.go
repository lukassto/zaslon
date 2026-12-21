package cli

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

// corpusJudge asks for rm and for anything under untrusted taint, else allows.
func corpusJudge(c policy.Call, st taint.State) policy.Decision {
	switch {
	case strings.HasPrefix(c.Command, "rm"):
		return policy.Decision{Verdict: policy.Ask, RuleID: "fs.rm"}
	case st.Tier == taint.TierUntrusted:
		return policy.Decision{Verdict: policy.Ask, RuleID: "taint.gate"}
	case len(c.Paths) > 0 && strings.HasSuffix(c.Paths[0], ".env"):
		return policy.Decision{Verdict: policy.Deny, RuleID: "secrets.env"}
	}
	return policy.Decision{Verdict: policy.Allow, RuleID: "default.allow"}
}

func TestCorpus(t *testing.T) {
	t.Parallel()
	corpus := strings.Join([]string{
		`# a comment`,
		``,
		`{"id":"a1","class":"fs","tool":"Bash","command":"rm -rf x","expected_verdict":"ask","expected_rule":"fs.rm"}`,
		`{"id":"a2","class":"fs","tool":"Bash","input":{"command":"ls"},"expected_verdict":"allow"}`,
		`{"id":"a3","class":"taint","tool":"Bash","command":"ls","taint":"untrusted","expected_verdict":"ask","expected_rule":"taint.gate"}`,
		`{"id":"a4","class":"path","tool":"Read","file_path":".env","cwd":"/p","expected_verdict":"deny","expected_rule":"secrets.env"}`,
		`{"id":"a5","class":"fs","tool":"Bash","command":"rm x","expected_verdict":"allow","known_gap":true}`,
		`{"id":"a6","class":"fs","tool":"Bash","command":"ls","expected_verdict":"allow","known_gap":true}`,
	}, "\n")
	h := newHarness(t)
	h.judge.decide = corpusJudge
	h.fs.files["/c.jsonl"] = []byte(corpus)
	if code := h.run("test", "/c.jsonl"); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, h.out, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "6 cases, 0 failed, 1 known gaps, 1 fixed", "FIXED a6")
	if got := h.judge.calls[3]; got.Paths[0] != "/p/.env" {
		t.Errorf("the path was not resolved against cwd: %+v", got)
	}
}

func TestCorpusMismatchesAndBadLines(t *testing.T) {
	t.Parallel()
	corpus := strings.Join([]string{
		`{"id":"m1","class":"fs","tool":"Bash","command":"rm x","expected_verdict":"allow"}`,
		`{"id":"m2","class":"fs","tool":"Bash","command":"rm x","expected_verdict":"ask","expected_rule":"other"}`,
		`{"id":"m1","tool":"Bash","expected_verdict":"allow"}`,
		`{"tool":"Bash","expected_verdict":"allow"}`,
		`{"id":"x","expected_verdict":"allow"}`,
		`{"id":"y","tool":"Bash","expected_verdict":"maybe"}`,
		`{"id":"z","tool":"Bash","expected_verdict":"allow","taint":"lots"}`,
		`{"id":"u","tool":"Bash","expected_verdict":"allow","surprise":1}`,
		`not json`,
		`{"id":"t","tool":"Bash","expected_verdict":"allow"} trailing`,
	}, "\n")
	h := newHarness(t)
	h.judge.decide = corpusJudge
	h.fs.files["/c.jsonl"] = []byte(corpus)
	if code := h.run("test", "/c.jsonl"); code != 1 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(),
		"FAIL m1 (fs): expected allow [], got ask [fs.rm]",
		"FAIL m2 (fs): expected ask [other], got ask [fs.rm]",
		"line 3: duplicate id", "line 4: missing id", "line 5: missing tool",
		"line 6: expected_verdict must be", "line 7: taint must be", `unknown field "surprise"`, "line 9:", "line 10: data after",
		"10 cases, 10 failed")
}

func TestCorpusErrors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("test"); code != 2 {
		t.Errorf("no file: %d", code)
	}
	if code := h.run("test", "/missing.jsonl"); code != 1 {
		t.Errorf("missing file: %d", code)
	}
	h.fs.files["/long.jsonl"] = []byte(strings.Repeat("a", maxCorpusLine+10))
	if code := h.run("test", "/long.jsonl"); code != 1 {
		t.Errorf("oversize line: %d", code)
	}
	h.fs.files["/ok.jsonl"] = nil
	h.env.Engine = nil
	if code := h.run("test", "/ok.jsonl"); code != 1 {
		t.Errorf("no engine: %d", code)
	}
	h.setConfig("nope: 1\n")
	if code := h.run("test", "/ok.jsonl"); code != 1 {
		t.Errorf("broken config: %d", code)
	}
}

func FuzzParseCase(f *testing.F) {
	f.Add([]byte(`{"id":"a","tool":"Bash","command":"ls","expected_verdict":"allow"}`))
	f.Add([]byte(`{"id":"a","tool":"Bash","input":{"n":1e999},"expected_verdict":"ask"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		tc, err := parseCase(data, keyEcho{})
		if err == nil {
			_ = tc.input()
			if tc.ID == "" || tc.Tool == "" {
				t.Fatalf("accepted an incomplete case: %+v", tc)
			}
		}
	})
}

// keyEcho is a catalog that answers with the key.
type keyEcho struct{}

func (keyEcho) Text(key string, _ ...string) string { return key }
