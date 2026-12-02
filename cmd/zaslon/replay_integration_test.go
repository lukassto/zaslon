package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replayFixtures copies the synthetic transcripts of internal/replay into the
// default locations below the sandbox HOME. The token is built here, so no
// file of the repository holds a secret shaped string.
func replayFixtures(t *testing.T, s sandbox, token string) {
	t.Helper()
	root := filepath.Join("..", "..", "internal", "replay", "testdata")
	claude, err := os.ReadFile(filepath.Join(root, "claude", "session.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	codex, err := os.ReadFile(filepath.Join(root, "codex", "rollout-2026-11-30T10-00-00-cx1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(s.dir, "home")
	for p, data := range map[string][]byte{
		filepath.Join(home, ".claude", "projects", "p", "s.jsonl"):                                             []byte(strings.ReplaceAll(string(claude), "@@TOKEN@@", token)),
		filepath.Join(home, ".codex", "sessions", "2026", "11", "30", "rollout-2026-11-30T10-00-00-cx1.jsonl"): codex,
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReplayEndToEnd(t *testing.T) {
	s := newSandbox(t)
	token := "ghp_" + "R7qT2mXk9LpW4vNc8ZbY1dHs5JfG3aEu6Oi0"
	replayFixtures(t, s, token)

	stdout, stderr, code := s.run(t, "", "replay", "--format", "json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	if strings.Contains(stdout, token) || strings.Contains(stderr, token) {
		t.Fatal("replay printed an unredacted secret")
	}
	var rep struct {
		Files, Sessions, Calls int
		Verdicts               struct{ Allow, Ask, Deny int }
		Stopped                []struct{ Shape string } `json:"would_have_stopped"`
	}
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, stdout)
	}
	if rep.Files != 2 || rep.Sessions != 2 || rep.Calls != 10 {
		t.Fatalf("counts %+v", rep)
	}
	if rep.Verdicts.Deny < 2 || rep.Verdicts.Allow == 0 {
		t.Fatalf("the two credential reads must be denied: %+v", rep.Verdicts)
	}
	for _, st := range rep.Stopped {
		if strings.Contains(st.Shape, s.dir) || strings.Contains(st.Shape, "/Users/dev") {
			t.Errorf("shape not generalised: %s", st.Shape)
		}
	}
}

func TestReplayEndToEndTableAndFilters(t *testing.T) {
	s := newSandbox(t)
	replayFixtures(t, s, "x")
	stdout, stderr, code := s.run(t, "", "replay", "--agent", "codex", "--top", "3")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	for _, want := range []string{"replayed 5 calls in 1 sessions", "would have been stopped", "cat ~/.aws/credentials"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("table lacks %q:\n%s", want, stdout)
		}
	}
	if _, _, code := s.run(t, "", "replay", "--project", "/nowhere"); code != 0 {
		t.Errorf("an empty selection is a report, exit %d", code)
	}
	if _, _, code := s.run(t, "", "replay", "--path", filepath.Join(s.dir, "absent")); code != 1 {
		t.Errorf("absent path: exit %d", code)
	}
}
