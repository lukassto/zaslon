package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestChainMatchesGolden pins the exact bytes of a chain, hashes included, as
// the hard coded implementation wrote them before limits and formats became data.
func TestChainMatchesGolden(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.jsonl")
	l, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	l.deps.Clock = clockFunc(func() time.Time { return time.Date(2026, 12, 1, 11, 0, 0, 123456789, time.UTC) })
	long := strings.Repeat("ä", 300) + "\xff"
	entries := []Entry{
		{Event: "pre", Session: "raw-session-id", Tool: "Bash", Verdict: "ask", Rule: "r1", Reason: "why", InputSHA256: HashInput([]byte("ls")), Preview: "ls -la", Host: "claude-code", ZaslonVersion: "dev"},
		{Event: "post", Tool: "Read"},
		{Event: long, Tool: long, Verdict: long, Rule: long, Reason: long, Host: long, ZaslonVersion: long, Preview: strings.Repeat("p", 500)},
		{Event: "doctor"},
	}
	for _, e := range entries {
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/chain.golden.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("chain differs from golden:\n%s", got)
	}
	rep, err := Verify("testdata/chain.golden.jsonl")
	if err != nil || !rep.OK || rep.Entries != 4 || !rep.StartsChain {
		t.Errorf("the golden chain must verify: %+v, %v", rep, err)
	}
}

// TestProblemTextsMatchTheirOldWording pins the texts Verify reports.
func TestProblemTextsMatchTheirOldWording(t *testing.T) {
	golden, err := os.ReadFile("testdata/chain.golden.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(golden), "\n")
	tests := []struct {
		name string
		data string
		want string
	}{
		{"not json", "x\n", "not a valid entry: invalid character 'x' looking for beginning of value"},
		{"wrong version", strings.Replace(lines[0], `"v":1`, `"v":0`, 1), "unsupported version 0"},
		{"newer version", strings.Replace(lines[0], `"v":1`, `"v":2`, 1), "entry format version 2 is newer than the version 1 this build reads, update zaslon"},
		{"bad prev", strings.Replace(lines[0], `"prev":"0`, `"prev":"Z`, 1), "prev is not a SHA-256"},
		{"not canonical", strings.Replace(lines[0], `"v":1,`, `"v": 1,`, 1), "not the canonical encoding"},
		{"bad hash", strings.Replace(lines[0], `"event":"pre"`, `"event":"prf"`, 1), "hash does not match content"},
		{"broken chain", lines[0] + lines[2], "prev does not match the previous entry"},
		{"too long", strings.Repeat("a", maxLine+10) + "\n", "line longer than 16384 bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "x.jsonl")
			if err := os.WriteFile(p, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			rep, err := Verify(p)
			if err != nil || rep.OK || rep.Problem != tt.want {
				t.Errorf("report = %+v, %v, want problem %q", rep, err, tt.want)
			}
		})
	}
}
