package notify

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSecretsResolve(t *testing.T) {
	cfg := mustConfig(t)
	const value = "the-secret-value"
	newSecrets := func(goos string) (Secrets, *memFS, *fakeRunner) {
		fsys := newMemFS(newClock().Now)
		run := &fakeRunner{out: value + "\n"}
		return Secrets{Cfg: cfg, FS: fsys, Run: run, GOOS: goos, Home: "/home/p"}, fsys, run
	}
	ctx := context.Background()

	t.Run("macOS keychain", func(t *testing.T) {
		s, _, run := newSecrets("darwin")
		got, err := s.Resolve(ctx, CredRef{Keychain: "phone"})
		if err != nil || got != value {
			t.Fatalf("got %q, %v", got, err)
		}
		if want := "security find-generic-password -s zaslon-notify -a phone -w"; run.calls[0] != want {
			t.Errorf("call %q, want %q", run.calls[0], want)
		}
	})
	t.Run("Linux secret service", func(t *testing.T) {
		s, _, run := newSecrets("linux")
		if _, err := s.Resolve(ctx, CredRef{Keychain: "phone"}); err != nil {
			t.Fatal(err)
		}
		if want := "secret-tool lookup service zaslon-notify account phone"; run.calls[0] != want {
			t.Errorf("call %q, want %q", run.calls[0], want)
		}
	})
	t.Run("no keychain elsewhere", func(t *testing.T) {
		s, _, _ := newSecrets("plan9")
		if _, err := s.Resolve(ctx, CredRef{Keychain: "phone"}); !errors.Is(err, ErrSecretUnavailable) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("private file and home expansion", func(t *testing.T) {
		posixFixtures(t)
		s, fsys, _ := newSecrets("linux")
		_ = fsys.WriteFile("/home/p/tok", []byte(value+"\n"), 0o600)
		for _, ref := range []string{"/home/p/tok", "~/tok"} {
			if got, err := s.Resolve(ctx, CredRef{File: ref}); err != nil || got != value {
				t.Errorf("%s: %q, %v", ref, got, err)
			}
		}
	})
	t.Run("file readable by others", func(t *testing.T) {
		s, fsys, _ := newSecrets("linux")
		_ = fsys.WriteFile("/home/p/tok", []byte(value), 0o644)
		if _, err := s.Resolve(ctx, CredRef{File: "/home/p/tok"}); !errors.Is(err, ErrSecretMode) {
			t.Errorf("err = %v", err)
		}
		s.Modeless = true
		if _, err := s.Resolve(ctx, CredRef{File: "/home/p/tok"}); err != nil {
			t.Errorf("a platform without modes: %v", err)
		}
	})
	t.Run("missing, empty and oversized", func(t *testing.T) {
		s, fsys, _ := newSecrets("linux")
		_ = fsys.WriteFile("/empty", []byte("\n"), 0o600)
		_ = fsys.WriteFile("/big", []byte(strings.Repeat("x", int(cfg.Limits.SecretBytes)+1)), 0o600)
		_ = fsys.WriteFile("/two", []byte("a\nb"), 0o600)
		for _, p := range []string{"/none", "/empty", "/big", "/two"} {
			if _, err := s.Resolve(ctx, CredRef{File: p}); !errors.Is(err, ErrSecretUnavailable) {
				t.Errorf("%s: err = %v", p, err)
			}
		}
	})
	t.Run("a failing tool", func(t *testing.T) {
		s, _, run := newSecrets("darwin")
		run.err = errors.New("exit 44 " + value)
		_, err := s.Resolve(ctx, CredRef{Keychain: "phone"})
		if !errors.Is(err, ErrSecretUnavailable) || strings.Contains(err.Error(), value) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("an optional reference", func(t *testing.T) {
		s, _, _ := newSecrets("darwin")
		if got, err := s.Resolve(ctx, CredRef{}); got != "" || err != nil {
			t.Errorf("got %q, %v", got, err)
		}
	})
}
