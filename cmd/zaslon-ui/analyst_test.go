package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnalystModeServesOnStdio starts zaslon-ui the way `zaslon mcp analyst`
// does and talks to it: the index views answer a query, and nothing else is
// written to standard output.
func TestAnalystModeServesOnStdio(t *testing.T) {
	dir := t.TempDir()
	args := []string{
		"--mcp-analyst", "--state-dir", filepath.Join(dir, "state"), "--audit-file", filepath.Join(dir, "audit.jsonl"),
		"--config-dir", dir, "--policy-file", filepath.Join(dir, "policy.yml"), "--zaslon", filepath.Join(dir, "no-such-zaslon"),
		"--zaslon-version", versionOf(),
	}
	in := strings.NewReader(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"query","arguments":{"sql":"SELECT COUNT(*) AS n FROM calls"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"query","arguments":{"sql":"DELETE FROM calls"}}}`,
	}, "\n") + "\n")
	var out, errw bytes.Buffer
	if code := run(context.Background(), args, in, &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 answers, got %d: %s", len(lines), out.String())
	}
	if !strings.Contains(lines[1], `\"rows\":[[0]]`) {
		t.Errorf("count answer = %s", lines[1])
	}
	if !strings.Contains(lines[2], `"isError":true`) {
		t.Errorf("a write must be refused, got %s", lines[2])
	}
}
