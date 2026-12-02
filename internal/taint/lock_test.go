package taint

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/taint/system"
)

// heldLockStore opens a store whose lock waits only briefly and returns the
// release function of a lock somebody else holds.
func heldLockStore(t *testing.T) (*Store, func()) {
	t.Helper()
	cfg := defaults
	cfg.Locks.Wait = 20 * time.Millisecond
	s, err := New(filepath.Join(t.TempDir(), "state"), cfg, SystemDeps(cfg))
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := SystemDeps(cfg).Locker.Lock(s.lockPath())
	if err != nil {
		t.Fatal(err)
	}
	return s, unlock
}

func TestMarkFailsWhenLockIsHeld(t *testing.T) {
	s, unlock := heldLockStore(t)
	defer unlock()
	src := Source{Kind: "k", Ref: "r", Tier: TierSemi}
	if err := s.Mark("s", src); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Mark must report a held lock, got %v", err)
	}
	if err := s.Clear("s"); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Clear must report a held lock, got %v", err)
	}
	if _, err := s.Prune(time.Hour); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Prune must report a held lock, got %v", err)
	}
}

// failingLocker returns a fixed error.
type failingLocker struct{ err error }

func (f failingLocker) Lock(string) (func(), error) { return nil, f.err }

func TestOtherLockErrorsAreWrapped(t *testing.T) {
	s := newStore(t)
	cause := errors.New("disk on fire")
	s.deps.Locker = failingLocker{cause}
	err := s.Mark("s", Source{Kind: "k", Tier: TierSemi})
	if !errors.Is(err, cause) || errors.Is(err, ErrLockTimeout) {
		t.Errorf("err = %v", err)
	}
	if got := err.Error(); got != "taint: lock: disk on fire" {
		t.Errorf("text = %q", got)
	}
	_ = system.ErrTimeout
}
