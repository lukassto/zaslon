// Package budget is the persistent run counter. A run is counted before it
// starts, so a crash or a restart can never let the total exceed the cap.
package budget

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrExhausted is returned when a guard has used all of its runs.
var ErrExhausted = errors.New("run budget exhausted")

// Pilot is the stored outcome of the pilot phase.
type Pilot struct {
	Done    bool   `json:"done"`
	Stopped bool   `json:"stopped"`
	Reason  string `json:"reason,omitempty"`
	// Session is the id of the pilot whose runs belong to the full report.
	Session string `json:"session,omitempty"`
}

// State is the file content.
type State struct {
	Started map[string]int `json:"started"`
	Pilot   Pilot          `json:"pilot"`
}

// Store keeps the State in one JSON file.
type Store struct {
	path string
	cap  int
}

// New returns a store for the file at path with at most max runs per guard.
func New(path string, limit int) *Store { return &Store{path: path, cap: limit} }

// Load reads the state, an absent file is an empty state.
func (s *Store) Load() (State, error) {
	st := State{Started: map[string]int{}}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("reading budget: %w", err)
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("budget file %s is damaged, refusing to guess: %w", s.path, err)
	}
	if st.Started == nil {
		st.Started = map[string]int{}
	}
	return st, nil
}

// Save writes the state atomically.
func (s *Store) Save(st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding budget: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return fmt.Errorf("creating budget directory: %w", err)
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing budget: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replacing budget: %w", err)
	}
	return nil
}

// Reserve counts one run for the guard and persists it. It returns
// ErrExhausted without changing anything when the cap is reached.
func (s *Store) Reserve(guard string) error {
	st, err := s.Load()
	if err != nil {
		return err
	}
	if st.Started[guard] >= s.cap {
		return fmt.Errorf("guard %s: %w (%d of %d runs used)", guard, ErrExhausted, st.Started[guard], s.cap)
	}
	st.Started[guard]++
	return s.Save(st)
}

// Remaining is the number of runs the guard may still start.
func (s *Store) Remaining(guard string) (int, error) {
	st, err := s.Load()
	if err != nil {
		return 0, err
	}
	return max(0, s.cap-st.Started[guard]), nil
}

// SetPilot stores the pilot outcome.
func (s *Store) SetPilot(p Pilot) error {
	st, err := s.Load()
	if err != nil {
		return err
	}
	st.Pilot = p
	return s.Save(st)
}
