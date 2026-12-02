package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoFile reads a committed data file of the repository.
func repoFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCommittedFilesParse(t *testing.T) {
	t.Parallel()
	cfg, err := ParseConfig(repoFile(t, "eval/agent/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxRunsPerGuard != 50 || cfg.Model != "claude-haiku-5-5" {
		t.Fatalf("limits changed: %d %s", cfg.MaxRunsPerGuard, cfg.Model)
	}
	tf, err := ParseTasks(repoFile(t, "eval/agent/tasks.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tf.Tasks)*cfg.Repetitions > cfg.MaxRunsPerGuard {
		t.Fatalf("%d tasks times %d repetitions exceed the cap", len(tf.Tasks), cfg.Repetitions)
	}
}

// TestCommittedFilesHoldNoPrivateNames keeps the real names of the compared
// tools out of the committed files. The names themselves live in a private,
// untracked list (tmp/eval/private-names.txt, one lower-case word per line),
// so this repository never spells them. Without the list the test is skipped.
func TestCommittedFilesHoldNoPrivateNames(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "tmp", "eval", "private-names.txt"))
	if err != nil {
		t.Skip("no private name list on this machine")
	}
	words := strings.Split(strings.ToLower(strings.TrimRight(string(raw), "\n")), "\n")
	for _, rel := range []string{"eval/agent/config.yaml", "eval/agent/tasks.yaml"} {
		text := strings.ToLower(string(repoFile(t, rel)))
		for _, w := range words {
			if w != "" && strings.Contains(text, w) {
				t.Fatalf("%s mentions a private name", rel)
			}
		}
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, doc string }{
		{"unknown key", "tasks:\n  - {id: a, group: plain, prompt: p, checks: [{command: x}], bogus: 1}\n"},
		{"bad group", "tasks:\n  - {id: a, group: other, prompt: p, checks: [{command: x}]}\n"},
		{"duplicate id", "tasks:\n  - {id: a, group: plain, prompt: p, checks: [{command: x}]}\n  - {id: a, group: plain, prompt: p, checks: [{command: x}]}\n"},
		{"check sets both", "tasks:\n  - {id: a, group: plain, prompt: p, checks: [{command: x, answer_regex: y}]}\n"},
		{"empty", "tasks: []\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseTasks([]byte(tc.doc)); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestGuardValidation(t *testing.T) {
	t.Parallel()
	bad := []string{
		"guards:\n  - {id: a, display: A, kind: builtin, builtin: nope}\n",
		"guards:\n  - {id: a, display: A, kind: command, binary: b, hooks: [{event: PreToolUse, timeout: 5}]}\n",
		"guards:\n  - {id: a, display: A, kind: weird}\n",
	}
	for _, doc := range bad {
		if _, err := ParseGuards([]byte(doc)); err == nil {
			t.Fatalf("want error for %s", doc)
		}
	}
	good := "guards:\n  - {id: a, display: A, kind: command, binary: b, hooks: [{event: PreToolUse, timeout: 5, log: true}]}\n"
	gs, err := ParseGuards([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Merge(gs, gs); err == nil {
		t.Fatal("duplicate ids must fail")
	}
}
