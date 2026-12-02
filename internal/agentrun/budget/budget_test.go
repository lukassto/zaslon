package budget

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReserveCapsAcrossRestarts(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sub", "budget.json")
	s := New(path, 2)
	for range 2 {
		if err := s.Reserve("g"); err != nil {
			t.Fatal(err)
		}
	}
	// A new store on the same file is a restart.
	if err := New(path, 2).Reserve("g"); !errors.Is(err, ErrExhausted) {
		t.Fatalf("want ErrExhausted, got %v", err)
	}
	if err := New(path, 2).Reserve("other"); err != nil {
		t.Fatalf("another guard has its own budget: %v", err)
	}
	if n, _ := s.Remaining("g"); n != 0 {
		t.Fatalf("remaining %d", n)
	}
}

func TestDamagedFileRefuses(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "b.json")
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New(path, 5).Reserve("g"); err == nil {
		t.Fatal("a damaged budget file must not reset the counter")
	}
}

func TestPilotRoundTrip(t *testing.T) {
	t.Parallel()
	s := New(filepath.Join(t.TempDir(), "b.json"), 5)
	if err := s.SetPilot(Pilot{Done: true, Stopped: true, Reason: "r"}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Load()
	if err != nil || !st.Pilot.Stopped || st.Pilot.Reason != "r" {
		t.Fatalf("got %+v %v", st, err)
	}
}
