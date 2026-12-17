package audit

import (
	"bytes"
	"strings"
	"testing"
)

func commitLines(t *testing.T) [][]byte {
	t.Helper()
	l, err := Open(t.TempDir() + "/a.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	entries := []Entry{
		{Event: "pre", Tool: "Bash", Verdict: "ask"},
		{Event: "pre", Tool: "Bash", Verdict: "deny", Rule: "r", Preview: string(bytes.Repeat([]byte("p"), 200)), Project: "/work/proj", ZaslonVersion: "1.2.3"},
		{Event: "post", Preview: "quote \" and <tag> and \\ backslash  "},
	}
	for _, e := range entries {
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	var lines [][]byte
	if _, err := Scan(l.path, func(e Entry) {
		line, err := Line(e)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}); err != nil {
		t.Fatal(err)
	}
	return lines
}

func TestCommitmentReproducesTheHash(t *testing.T) {
	for i, line := range commitLines(t) {
		c, e, err := Commit(line)
		if err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		got, err := c.Hash(e.Prev)
		if err != nil || got != e.Hash {
			t.Errorf("line %d: hash %q, %v", i, got, err)
		}
		if bytes.Contains(c.Tail, []byte(`"time"`)) || bytes.Contains(c.Tail, []byte(`"tool"`)) {
			t.Errorf("line %d: the tail holds the start of the body: %q", i, c.Tail)
		}
		if other, _ := c.Hash(strings.Repeat("1", 64)); other == e.Hash {
			t.Errorf("line %d: another previous hash gives the same hash", i)
		}
	}
}

func TestCommitmentRefusesDamage(t *testing.T) {
	line := commitLines(t)[1]
	c, e, err := Commit(line)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]Commitment{
		"short state": {State: c.State[:10], Tail: c.Tail},
		"no marker":   {State: c.State, Tail: c.Tail[:len(c.Tail)-1]},
		"long tail":   {State: c.State, Tail: append(bytes.Repeat([]byte("x"), 200), c.Tail...)},
		"empty":       {},
	}
	for name, bad := range cases {
		if _, err := bad.Hash(e.Prev); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := c.Hash("zz"); err == nil {
		t.Error("a previous hash that is not hex was accepted")
	}
	if _, _, err := Commit(append(bytes.Clone(line), ' ')); err == nil {
		t.Error("a line that is not canonical was committed")
	}
}
