package taint

import (
	"bytes"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"
)

const testSuffix = ".fp"

func TestSidecarRoundTripAndMissing(t *testing.T) {
	s := newStore(t)
	got, err := s.ReadSidecar("s1", testSuffix)
	if err != nil || got != nil {
		t.Fatalf("missing sidecar: %q, %v", got, err)
	}
	err = s.UpdateSidecar("s1", testSuffix, func(old []byte) ([]byte, error) {
		if old != nil {
			t.Errorf("first update saw %q", old)
		}
		return []byte("one"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = s.UpdateSidecar("s1", testSuffix, func(old []byte) ([]byte, error) { return append(old, "+two"...), nil })
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(s.sidecarPath("s1", testSuffix))
	if err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("sidecar mode %v, %v, want 0600", fi.Mode(), err)
	}
	if got, _ := s.ReadSidecar("s1", testSuffix); string(got) != "one+two" {
		t.Errorf("content %q", got)
	}
	if other, _ := s.ReadSidecar("s2", testSuffix); other != nil {
		t.Errorf("another session sees %q", other)
	}
}

func TestSidecarRefusesUnknownSuffixAndFnError(t *testing.T) {
	s := newStore(t)
	if _, err := s.ReadSidecar("s", ".evil"); err == nil {
		t.Error("an unlisted suffix was read")
	}
	if err := s.UpdateSidecar("s", ".evil", nil); err == nil {
		t.Error("an unlisted suffix was written")
	}
	boom := errors.New("boom")
	if err := s.UpdateSidecar("s", testSuffix, func([]byte) ([]byte, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Errorf("fn error: %v", err)
	}
	if got, _ := s.ReadSidecar("s", testSuffix); got != nil {
		t.Error("a failed update left a file")
	}
}

func TestSidecarTooLargeIsCorrupt(t *testing.T) {
	s := newStore(t)
	big := bytes.Repeat([]byte("x"), int(s.cfg.Limits.MaxSidecar)+10)
	if err := s.UpdateSidecar("s", testSuffix, func([]byte) ([]byte, error) { return big, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadSidecar("s", testSuffix); !errors.Is(err, ErrCorrupt) {
		t.Errorf("oversize sidecar: %v", err)
	}
	called := false
	err := s.UpdateSidecar("s", testSuffix, func([]byte) ([]byte, error) { called = true; return nil, nil })
	if !errors.Is(err, ErrCorrupt) || called {
		t.Errorf("update over damage: %v, fn called %v", err, called)
	}
}

func TestClearAndPruneRemoveSidecars(t *testing.T) {
	s := newStore(t)
	put := func(session string) {
		if err := s.UpdateSidecar(session, testSuffix, func([]byte) ([]byte, error) { return []byte("x"), nil }); err != nil {
			t.Fatal(err)
		}
	}
	put("a")
	if err := s.Clear("a"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ReadSidecar("a", testSuffix); got != nil {
		t.Error("Clear kept the sidecar")
	}
	put("b")
	now := time.Now().Add(48 * time.Hour)
	s.deps.Clock = clockFunc(func() time.Time { return now })
	n, err := s.Prune(time.Hour)
	if err != nil || n != 0 {
		t.Fatalf("prune: %d, %v (sidecars do not count as sessions)", n, err)
	}
	if got, _ := s.ReadSidecar("b", testSuffix); got != nil {
		t.Error("Prune kept an old sidecar")
	}
}
