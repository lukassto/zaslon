package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
)

func TestBundleIsReadableAndReproducible(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	args := []string{"-version", "1.2.0", "-out", dir, "-mtime", "1764000000"}
	if code := run(args, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	path := filepath.Join(dir, "zaslon-rules_1.2.0.tar.gz")
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := policy.ReadBundle(first, "1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if b.Version() != "1.2.0" || len(b.PackNames()) == 0 {
		t.Errorf("bundle %q with %d packs", b.Version(), len(b.PackNames()))
	}
	if code := run(args, &out, &errb); code != 0 {
		t.Fatalf("second run: %s", errb.String())
	}
	second, _ := os.ReadFile(path)
	if !bytes.Equal(first, second) {
		t.Error("two runs with the same input differ")
	}
}

func TestBadVersionFails(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-version", "dev", "-out", t.TempDir()}, &out, &errb); code != 1 {
		t.Errorf("exit %d", code)
	}
}
