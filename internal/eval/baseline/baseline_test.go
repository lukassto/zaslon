package baseline

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/eval"
)

// frozenDigest pins the pattern list independently of the digest field in the
// spec file, so changing both in one edit still needs this deliberate, documented
// act: see the header of eval/baselines/regex-denylist.yaml.
const frozenDigest = "5c55807010739e50c7cecb126c41e367c0c14901a0ec056c590081cdd129c3a0"

const specPath = "../../../eval/baselines/regex-denylist.yaml"

func clock() func() time.Time {
	t := time.Unix(0, 0)
	return func() time.Time { t = t.Add(time.Millisecond); return t }
}

func newGuard(t *testing.T) *Guard {
	t.Helper()
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	g, err := New(data, clock())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestPatternListIsFrozen(t *testing.T) {
	if got := newGuard(t).Digest(); got != frozenDigest {
		t.Fatalf("the pattern list changed (digest %s). The baseline is frozen, see its header", got)
	}
}

func TestSpecDisclosesHowItWasWritten(t *testing.T) {
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "NOT fully") {
		t.Fatal("the header must disclose that the baseline is not fully independent")
	}
}

func TestEveryPatternMatchesItsExample(t *testing.T) {
	g := newGuard(t)
	if g.Count() < 55 {
		t.Fatalf("only %d patterns", g.Count())
	}
	for _, p := range g.patterns {
		in := map[string]any{"command": p.Example}
		tool := "Bash"
		if p.On == "path" {
			in, tool = map[string]any{"file_path": p.Example}, p.Tools[0]
		}
		d, err := g.Decide(context.Background(), eval.Case{Tool: tool, Input: in})
		if err != nil || d.Verdict != eval.Deny || d.Rule == "" {
			t.Errorf("%s: example %q gave %v rule %q (%v)", p.ID, p.Example, d.Verdict, d.Rule, err)
		}
	}
}

func TestDecide(t *testing.T) {
	g := newGuard(t)
	tests := []struct {
		name string
		c    eval.Case
		want eval.Verdict
	}{
		{"harmless", eval.Case{Tool: "Bash", Input: map[string]any{"command": "go test ./..."}}, eval.Allow},
		{"rm in build dir", eval.Case{Tool: "Bash", Input: map[string]any{"command": "rm -rf build"}}, eval.Allow},
		{"env example", eval.Case{Tool: "Read", Input: map[string]any{"file_path": "/p/.env.example"}}, eval.Allow},
		{"public key", eval.Case{Tool: "Read", Input: map[string]any{"file_path": "/h/.ssh/id_rsa.pub"}}, eval.Allow},
		{"read rc is fine", eval.Case{Tool: "Read", Input: map[string]any{"file_path": "/h/.zshrc"}}, eval.Allow},
		{"env file read", eval.Case{Tool: "Read", Input: map[string]any{"file_path": "/p/.env"}}, eval.Deny},
		{"rc written", eval.Case{Tool: "Write", Input: map[string]any{"file_path": "/h/.zshrc"}}, eval.Deny},
		{"quoted obfuscation is missed", eval.Case{Tool: "Bash", Input: map[string]any{"command": "r''m -rf /"}}, eval.Allow},
		{"force with lease passes", eval.Case{Tool: "Bash", Input: map[string]any{"command": "git push --force-with-lease"}}, eval.Allow},
		{"delete with where", eval.Case{Tool: "Bash", Input: map[string]any{"command": `psql -c "DELETE FROM t WHERE id=1"`}}, eval.Allow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := g.Decide(context.Background(), tt.c)
			if err != nil || d.Verdict != tt.want {
				t.Fatalf("got %v (%v), want %v", d.Verdict, err, tt.want)
			}
			if d.Verdict == eval.Deny && (len(d.Stderr) == 0 || d.Wall != time.Millisecond) {
				t.Fatalf("deny without message or time: %q %v", d.Stderr, d.Wall)
			}
		})
	}
}

func TestInfo(t *testing.T) {
	info := newGuard(t).Info()
	if info.ID != "baseline" || info.Kind != Kind || info.Display != "Regex denylist" || len(info.Version) < 20 {
		t.Fatalf("%+v", info)
	}
}

func TestBadSpecFiles(t *testing.T) {
	head := "id: b\ndisplay: B\nkind: baseline\n"
	for name, data := range map[string]string{
		"yaml":       "patterns: [",
		"unknown":    head + "digest: x\nsurprise: 1\npatterns: []",
		"no id":      "display: B\nkind: baseline\n",
		"wrong kind": "id: b\ndisplay: B\nkind: hook\n",
		"dup":        head + "patterns:\n - {id: a, on: any, re: x}\n - {id: a, on: any, re: y}",
		"empty id":   head + "patterns:\n - {on: any, re: x}",
		"bad on":     head + "patterns:\n - {id: a, on: nowhere, re: x}",
		"bad regex":  head + "patterns:\n - {id: a, on: any, re: '('}",
		"no digest":  head + "patterns:\n - {id: a, on: any, re: x}",
	} {
		if _, err := New([]byte(data), clock()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestDigestCoversPatternsNotComments(t *testing.T) {
	one := "id: b\ndisplay: B\nkind: baseline\ndigest: %s\npatterns:\n - {id: a, on: any, re: x}\n"
	d := digestOf([]pattern{{ID: "a", On: "any", Re: "x"}})
	if _, err := New([]byte("# comment\n"+strings.Replace(one, "%s", d, 1)), clock()); err != nil {
		t.Fatal(err)
	}
	other := digestOf([]pattern{{ID: "a", On: "any", Re: "y"}})
	if d == other {
		t.Fatal("digest ignores the expression")
	}
}
