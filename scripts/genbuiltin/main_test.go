package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestCheckFailsOnDrift writes the generated files, then damages one, then
// removes another: -check must report both and pass on the intact tree.
func TestCheckFailsOnDrift(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"internal/policy", "internal/messages", "internal/mcp", "internal/mcphost", "internal/notify", "docs/reference/schema"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"-root", root}, &out, &errb); code != 0 {
		t.Fatalf("generate: exit %d: %s", code, errb.String())
	}
	if code := run([]string{"-root", root, "-check"}, &out, &errb); code != 0 {
		t.Fatalf("check on a fresh tree: exit %d: %s", code, errb.String())
	}
	cat := filepath.Join(root, "internal/messages/generated_catalog.go")
	if err := os.WriteFile(cat, []byte("package messages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-root", root, "-check"}, &out, &errb); code != 1 {
		t.Errorf("check on a damaged file: exit %d, want 1", code)
	}
	if err := os.Remove(filepath.Join(root, "internal/policy/generated_tables.go")); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	run([]string{"-root", root, "-check"}, &out, &errb)
	if !bytes.Contains(errb.Bytes(), []byte("generated_tables.go")) {
		t.Errorf("check does not name the missing file: %s", errb.String())
	}
}
