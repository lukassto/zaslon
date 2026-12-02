package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	out := t.TempDir()
	var stderr bytes.Buffer
	if code := run([]string{"-results", "testdata", "-out", out, "-corpus", "synthetic"}, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(out, "numbers-synthetic-protection.svg")); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	if code := run([]string{"-results", empty, "-out", out}, &stderr); code != 1 {
		t.Fatalf("no results must fail, exit %d", code)
	}
	if code := run([]string{"-results", "testdata", "-out", out, "-corpus", "dev"}, &stderr); code != 1 {
		t.Fatal("unknown corpus must fail")
	}
	if code := run([]string{"-bogus"}, &stderr); code != 2 {
		t.Fatal("bad flag")
	}
	blocker := filepath.Join(out, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-results", "testdata", "-out", filepath.Join(blocker, "x"), "-corpus", "synthetic"}, &stderr); code != 1 {
		t.Fatal("unwritable output must fail")
	}
}

func TestGenerateWritesWellFormedSVG(t *testing.T) {
	out := t.TempDir()
	if err := generate("testdata", out, "synthetic"); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(filepath.Join(out, "numbers-*.svg"))
	if err != nil || len(names) == 0 {
		t.Fatalf("no charts written: %v", err)
	}
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			if _, err := dec.Token(); err != nil {
				if !errors.Is(err, io.EOF) {
					t.Errorf("%s is not well-formed XML: %v", n, err)
				}
				break
			}
		}
	}
}

func TestGenerateFailsOnReadOnlyOutput(t *testing.T) {
	out := t.TempDir()
	if err := os.Chmod(out, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(out, 0o700) })
	if err := generate("testdata", out, "synthetic"); err == nil {
		t.Skip("running as a user that ignores directory permissions")
	}
}
