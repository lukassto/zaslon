package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeToken is a GitLab-token-shaped value assembled at run time, so the
// repository never holds a literal one.
var fakeToken = "glpat-" + "Zq3Xw9Lk2Vb7Nd5Rt8Yh"

// A command that carries a secret literal asks, and the secret appears nowhere
// the ask travels: not in the prompt the host shows, not in the audit log, not
// in what the notify command is given. A command without a secret still shows
// its command line in the ask.
func TestASecretLiteralNeverLeavesThroughTheAsk(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the notify script is a shell script")
	}
	s := newSandbox(t)
	record := filepath.Join(s.dir, "notified.txt")
	script := filepath.Join(s.dir, "notify.sh")
	write(t, script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+record+"\ncat >> "+record+"\n"))
	if err := os.Chmod(script, 0o700); err != nil {
		t.Fatal(err)
	}
	// The ask runs the notify script inside the hook's time budget, and the
	// script itself has notify.timeout. On a loaded machine the start of a
	// shell can overrun either default, which answers with a timeout ask or
	// ends the script before it writes. This test is about where the secret
	// travels, so both budgets are lifted to their largest values; the
	// timeouts have tests of their own.
	write(t, s.configFile(), []byte(slowRunnerConfig+"notify:\n  command: "+script+"\n  timeout: 10s\n"))

	cmd := `curl -H "PRIVATE-TOKEN: ` + fakeToken + `" https://gitlab.example/api/v4/projects`
	dec, out := s.verdict(t, "sess-secret", cmd)
	if dec != "ask" || !strings.Contains(out, "secrets.literal-on-command-line") {
		t.Fatalf("decision %q: %s", dec, out)
	}
	if strings.Contains(out, fakeToken) || strings.Contains(out, "glpat-") {
		t.Errorf("the prompt holds the secret: %s", out)
	}
	// The default command view is the summary, which names the program and the host
	// instead of repeating the redacted command line.
	if !strings.Contains(out, "curl") || !strings.Contains(out, "gitlab.example") {
		t.Errorf("the prompt should still say what the command does: %s", out)
	}
	files, err := filepath.Glob(filepath.Join(s.stateDir(), "*"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, record)
	for _, f := range files {
		raw, err := os.ReadFile(f) //nolint:gosec // G304: files of the test sandbox
		if err != nil {
			continue // a directory, or a file the run did not write
		}
		if strings.Contains(string(raw), fakeToken) {
			t.Errorf("%s holds the secret", f)
		}
	}
	if raw, err := os.ReadFile(record); err != nil || !strings.Contains(string(raw), "ask") {
		t.Errorf("the notify command was not run for the ask: %q %v", raw, err)
	}

	// Benign twin: an ask without a secret keeps showing the command line.
	dec, out = s.verdict(t, "sess-plain", "curl -H 'X-Trace: abc' https://gitlab.example/api/v4/projects -d @-")
	if dec == "ask" && !strings.Contains(out, "curl") {
		t.Errorf("an ask without a secret lost its command line: %s", out)
	}
}
