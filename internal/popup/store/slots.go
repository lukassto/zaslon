package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const slotsDir = "slots"

// clockSkewSeconds is how far a slot file may lie ahead of the clock (timestamp
// granularity, a small correction by the time service) and still be live.
const clockSkewSeconds = 60

// Slots hands out the stacking position of a window, so windows of parallel
// requests lie beside each other and none hides another. A slot is a file made
// with O_EXCL: two hooks can never get the same one. The window script removes
// the file when it ends (a reminder outlives the hook), and a file older than
// the stale limit is taken over, so a crashed window cannot block a position.
type Slots struct {
	dir        string
	clock      Clock
	max        int
	staleAfter float64
}

// NewSlots opens the slot store with at most max positions; a slot older than
// staleSeconds counts as free.
func NewSlots(stateDir string, clock Clock, maxSlots, staleSeconds int) Slots {
	return Slots{dir: filepath.Join(stateDir, slotsDir), clock: clock, max: max(1, maxSlots), staleAfter: float64(staleSeconds)}
}

// Claim takes the lowest free position. path is the file to give back with
// [Release]. When every position is taken the windows share positions round
// robin and path is "": a crowd of requests then still moves each window.
func (s Slots) Claim() (slot int, path string, err error) {
	if err := EnsureDir(s.dir); err != nil {
		return 0, "", err
	}
	for i := range s.max {
		p := filepath.Join(s.dir, "slot-"+strconv.Itoa(i))
		if s.take(p) {
			return i, p, nil
		}
	}
	return s.crowded(), "", nil
}

// take creates the slot file, replacing one that went stale.
func (s Slots) take(path string) bool {
	for range 2 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, FileMode) //nolint:gosec // slot-N inside the private state directory
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", int64(s.clock()))
			return f.Close() == nil
		}
		if !errors.Is(err, os.ErrExist) {
			return false
		}
		info, serr := os.Lstat(path)
		if serr != nil || !s.stale(info) {
			return false
		}
		_ = os.Remove(path)
	}
	return false
}

// stale says whether a slot file is a leftover. A file from the future is one too:
// the clock was set back after a start without a battery, and the file was made
// before the shutdown that killed its window.
func (s Slots) stale(info os.FileInfo) bool {
	age := s.clock() - float64(info.ModTime().UnixNano())/1e9
	return age < -clockSkewSeconds || age >= s.staleAfter
}

// crowded picks a position when none is free: the oldest slot file's index.
func (s Slots) crowded() int {
	oldest, at := int64(1<<62), 0
	for i := range s.max {
		if info, err := os.Lstat(filepath.Join(s.dir, "slot-"+strconv.Itoa(i))); err == nil && info.ModTime().UnixNano() < oldest {
			oldest, at = info.ModTime().UnixNano(), i
		}
	}
	return at
}

// Release gives a position back. It is safe to call twice and for "".
func Release(path string) {
	if path != "" {
		_ = os.Remove(path)
	}
}
