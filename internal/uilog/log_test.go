package uilog

import (
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/fakesecret"
)

func newLogger(t *testing.T, mutate func(*Config)) (*Logger, Config, string) {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(&cfg)
	}
	path := filepath.Join(t.TempDir(), cfg.File)
	l, err := New(cfg, path, "ui", slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l, cfg, path
}

func TestOnlyAllowedFieldsAreWritten(t *testing.T) {
	t.Parallel()
	l, _, path := newLogger(t, nil)
	secret, err := fakesecret.Expand("{{fake:github_pat}}") // a fake value shaped like a credential
	if err != nil {
		t.Fatal(err)
	}
	l.Log(slog.LevelWarn, "request", F{"route", "/api/v1/overview"}, F{"status", 200}, F{"command", "curl -H 'Authorization: " + secret + "'"},
		F{"token", secret}, F{"path", "/home/someone/.ssh/id_rsa"}, F{"error_class", "exec"})
	l.Log(slog.LevelWarn, "bad event name with spaces and a secret "+secret)
	raw, _ := os.ReadFile(path)
	text := string(raw)
	for _, bad := range []string{secret, "command", "token", "id_rsa", "bad event"} {
		if strings.Contains(text, bad) {
			t.Errorf("the log holds %q: %s", bad, text)
		}
	}
	for _, want := range []string{`"route":"/api/v1/overview"`, `"status":200`, `"error_class":"exec"`, `"component":"ui"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the log lacks %q: %s", want, text)
		}
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestLongValuesAreCut(t *testing.T) {
	t.Parallel()
	l, cfg, path := newLogger(t, nil)
	l.Log(slog.LevelWarn, "request", F{"reason", strings.Repeat("é", 500)})
	raw, _ := os.ReadFile(path)
	if len(raw) > cfg.ValueMaxBytes+200 {
		t.Fatalf("a long value was written whole: %d bytes", len(raw))
	}
}

func TestRotation(t *testing.T) {
	t.Parallel()
	l, cfg, path := newLogger(t, func(c *Config) { c.MaxBytes = 2048; c.Keep = 2 })
	for i := 0; i < 200; i++ {
		l.Log(slog.LevelWarn, "request", F{"route", "/x"}, F{"status", 200})
	}
	_ = cfg
	for _, p := range []string{path, path + ".1", path + ".2"} {
		fi, err := os.Stat(p)
		if err != nil || fi.Size() > 2048+256 {
			t.Errorf("%s: %v %v", filepath.Base(p), fi, err)
		}
	}
	if _, err := os.Stat(path + ".3"); err == nil {
		t.Error("more files than keep")
	}
}

func TestTailFiltersByLevelAndKeepsTheEnd(t *testing.T) {
	t.Parallel()
	l, cfg, path := newLogger(t, nil)
	l.Log(slog.LevelDebug, "noise")
	for i := 0; i < 5; i++ {
		l.Log(slog.LevelWarn, "request", F{"status", 500 + i})
	}
	l.Log(slog.LevelError, "boom", F{"code", "x"})
	lines, err := Tail(cfg, path, 3, "warn")
	if err != nil || len(lines) != 3 || lines[2].Event != "boom" || lines[2].Level != "error" || lines[2].Fields["code"] != "x" {
		t.Fatalf("%+v %v", lines, err)
	}
	if all, _ := Tail(cfg, path, 0, ""); len(all) != 7 {
		t.Fatalf("got %d lines", len(all))
	}
	if _, err := Tail(cfg, path, 1, "loud"); err == nil {
		t.Fatal("an unknown level was accepted")
	}
	if none, err := Tail(cfg, filepath.Join(t.TempDir(), "missing"), 1, ""); err != nil || len(none) != 0 || none == nil {
		t.Fatalf("a missing log is an empty one: %v %v", none, err)
	}
}

func TestConfigIsStrict(t *testing.T) {
	t.Parallel()
	if _, err := ParseConfig([]byte("version: 1\nfile: x\nbogus: 1\n")); err == nil {
		t.Fatal("an unknown key was accepted")
	}
	c, _ := DefaultConfig()
	c.AllowedFields = nil
	if c.Validate() == nil {
		t.Fatal("an empty allow-list was accepted")
	}
}
