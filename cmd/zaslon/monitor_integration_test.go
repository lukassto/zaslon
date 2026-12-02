package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/cli"
)

// writeConfig stores a config.yml where the sandbox binary reads it.
func (s sandbox) writeConfig(t *testing.T, content string) {
	t.Helper()
	path := s.configFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestMonitorModeEndToEnd runs the real binary and the built-in packs: enforce
// asks or denies, monitor lets the same calls run and audits them, and the
// self-protection rule keeps denying in both modes.
func TestMonitorModeEndToEnd(t *testing.T) {
	s := newSandbox(t)
	readEnv := s.pre("Read", `{"file_path":`+quote(filepath.Join(s.project, ".env"))+`}`)
	readAWS := s.pre("Bash", `{"command":"cat ~/.aws/credentials"}`)
	selfProtect := s.pre("Bash", `{"command":"zaslon uninstall"}`)

	run := func(stdin string) string {
		stdout, stderr, code := s.run(t, stdin, "hook", "pre")
		if code != 0 {
			t.Fatalf("exit %d, stderr %s", code, stderr)
		}
		if stdout == "" {
			return ""
		}
		return decision(t, stdout)
	}

	if got := run(readEnv); got != "ask" {
		t.Fatalf("enforce: .env read = %q, want ask", got)
	}
	if got := run(selfProtect); got != "deny" {
		t.Fatalf("enforce: self-protection = %q, want deny", got)
	}

	s.writeConfig(t, "mode: monitor\n")
	if got := run(readEnv); got != "" {
		t.Errorf("monitor: .env read = %q, want a silent allow", got)
	}
	if got := run(readAWS); got != "" {
		t.Errorf("monitor: credential read = %q, want a silent allow", got)
	}
	if got := run(selfProtect); got != "deny" {
		t.Errorf("monitor: self-protection = %q, it must stay enforced", got)
	}

	report, stderr, code := s.run(t, "", "monitor", "report")
	if code != 0 {
		t.Fatalf("monitor report: exit %d, stderr %s", code, stderr)
	}
	if !strings.Contains(report, "would ask") || !strings.Contains(report, "would deny") || strings.Contains(report, "selfprotect.") {
		t.Errorf("report = %q", report)
	}

	doctor, _, _ := s.run(t, "", "doctor")
	if !strings.Contains(doctor, "Monitor mode is on") {
		t.Errorf("doctor does not warn about monitor mode:\n%s", doctor)
	}
}

// runInProcess runs the real wiring with the managed directory replaced, the
// one thing the binary cannot take from outside. The environment is the one
// of the sandbox, plus the variables of the settings env block an attacker may
// set.
func (s sandbox) runInProcess(t *testing.T, managedDir string, extraEnv map[string]string, stdin string, args ...string) (stdout string, code int) {
	t.Helper()
	vars := map[string]string{}
	for _, kv := range s.env() {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	maps.Copy(vars, extraEnv)
	t.Chdir(s.project)
	env, err := buildEnv(managedDir)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	env.Out, env.Err = &out, &errb
	env.In = strings.NewReader(stdin)
	env.Getenv = func(k string) string { return vars[k] }
	code = cli.Run(t.Context(), env, args)
	return out.String(), code
}

// TestManagedFileEndToEnd checks the managed layer with the real packs: a
// locked managed enforce beats a user monitor mode and the environment, and
// the doctor reports the file.
func TestManagedFileEndToEnd(t *testing.T) {
	s := newSandbox(t)
	managed := t.TempDir()
	s.writeConfig(t, "mode: monitor\nmonitor_rules: [secrets.*]\n")
	readEnv := s.pre("Read", `{"file_path":`+quote(filepath.Join(s.project, ".env"))+`}`)
	hostile := map[string]string{"ZASLON_MODE": "monitor"}

	out, code := s.runInProcess(t, managed, hostile, readEnv, "hook", "pre")
	if code != 0 || out != "" {
		t.Fatalf("user monitor mode, no managed file: exit %d, out %q, want a silent allow", code, out)
	}
	if err := os.WriteFile(filepath.Join(managed, "zaslon-managed.yml"), []byte("mode: enforce\nlock: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, code = s.runInProcess(t, managed, hostile, readEnv, "hook", "pre")
	if code != 0 || decision(t, out) != "ask" {
		t.Errorf("locked managed enforce: exit %d, out %q, want ask", code, out)
	}
	doctor, _ := s.runInProcess(t, managed, nil, "", "doctor")
	if !strings.Contains(doctor, "zaslon-managed.yml") {
		t.Errorf("doctor does not report the managed file:\n%s", doctor)
	}
}
