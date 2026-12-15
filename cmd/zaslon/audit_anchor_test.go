package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/cli"
)

// keystoreExec stands in for the OS key store, so the test never touches the
// real Keychain: it remembers one secret and reports no secret-tool.
type keystoreExec struct{ secret string }

func (k *keystoreExec) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	switch {
	case name == "security" && args[0] == "add-generic-password":
		k.secret = args[len(args)-1]
		return nil, nil
	case name == "security":
		return []byte(k.secret + "\n"), nil
	}
	return nil, errors.New("not available: " + name)
}

// runAnchor runs an audit command with the real wiring, a person who confirms
// and the fake key store.
func (s sandbox) runAnchor(t *testing.T, ks *keystoreExec, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	t.Setenv("HOME", filepath.Join(s.dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(s.dir, "config"))
	t.Chdir(s.project)
	env, err := buildEnv("")
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{}
	for _, kv := range s.env() {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	var out, errb bytes.Buffer
	env.Out, env.Err, env.In = &out, &errb, strings.NewReader("")
	env.Getenv = func(k string) string { return vars[k] }
	env.Exec = ks
	env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	code = cli.Run(t.Context(), env, args)
	return out.String(), errb.String(), code
}

// TestAuditAnchorEndToEnd runs the real binary on a log written by the hook,
// anchors and signs it, then cuts the tail and rewrites the file.
func TestAuditAnchorEndToEnd(t *testing.T) {
	s := newSandbox(t)
	for _, cmd := range []string{"ls", "cat ~/.aws/credentials", "pwd", "git status", "echo hi"} {
		if _, stderr, code := s.run(t, s.pre("Bash", `{"command":"`+cmd+`"}`), "hook", "pre"); code != 0 {
			t.Fatalf("hook: %d %s", code, stderr)
		}
	}
	log := filepath.Join(s.stateDir(), "audit.jsonl")
	if out, _, code := s.run(t, "", "audit", "verify"); code != 0 || !strings.Contains(out, "entries: 5") {
		t.Fatalf("verify: %d %s", code, out)
	}

	// Without a terminal the real binary refuses, whatever the flags say.
	if _, stderr, code := s.run(t, "", "audit", "keygen"); code != 1 || !strings.Contains(stderr, "terminal") {
		t.Errorf("keygen without terminal: %d %s", code, stderr)
	}

	ks := &keystoreExec{}
	if _, stderr, code := s.runAnchor(t, ks, "audit", "keygen"); code != 0 {
		t.Fatalf("keygen: %d %s", code, stderr)
	}
	anchors := filepath.Join(s.dir, "anchors", "audit-anchors.jsonl")
	if _, stderr, code := s.runAnchor(t, ks, "audit", "anchor", "--to-file", anchors); code != 0 {
		t.Fatalf("anchor: %d %s", code, stderr)
	}
	pub := filepath.Join(s.configDir, "zaslon", "audit-key.pub")
	verify := func() (string, int) {
		out, _, code := s.run(t, "", "audit", "verify", "--anchor", anchors, "--pubkey", pub)
		return out, code
	}
	if out, code := verify(); code != 0 || !strings.Contains(out, "anchor: ok, 1 anchors checked, 1 signed") {
		t.Fatalf("anchored verify: %d %s", code, out)
	}

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(raw), "\n")
	if err := os.WriteFile(log, []byte(strings.Join(lines[:3], "")), 0o600); err != nil { // cut the tail
		t.Fatal(err)
	}
	if _, _, code := s.run(t, "", "audit", "verify"); code != 0 {
		t.Errorf("a cut tail should pass the plain chain check, got %d", code)
	}
	if out, code := verify(); code != 1 || !strings.Contains(out, "anchor_problem") {
		t.Errorf("a cut tail must fail with the anchor: %d %s", code, out)
	}

	if err := os.Remove(log); err != nil { // whole file rewrite: a fresh chain at least as long as the anchored log
		t.Fatal(err)
	}
	// The commands that made the anchor wrote an auth or presence entry each, so
	// the anchored log held more than the five calls: write enough to pass its count.
	for range 10 {
		s.run(t, s.pre("Bash", `{"command":"ls"}`), "hook", "pre")
	}
	if _, _, code := s.run(t, "", "audit", "verify"); code != 0 {
		t.Errorf("a regenerated file should pass the plain chain check, got %d", code)
	}
	if out, code := verify(); code != 1 || !strings.Contains(out, "another hash") {
		t.Errorf("a rewrite must fail with the anchor: %d %s", code, out)
	}

	out, _, code := s.run(t, "", "audit", "export", "--format", "otlp-json")
	if code != 0 || !strings.Contains(out, "resourceLogs") {
		t.Errorf("export: %d %s", code, out)
	}
}
