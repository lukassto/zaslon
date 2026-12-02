package orchestrate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/agentrun/model"
)

// RunStore keeps the aggregate record of every finished run, one JSON line
// each. The file survives restarts, so the full report can use pilot runs.
type RunStore struct{ Path string }

// Append adds one run.
func (s RunStore) Append(r model.Run) error {
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("encoding run: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o750); err != nil {
		return fmt.Errorf("creating run store directory: %w", err)
	}
	f, err := os.OpenFile(s.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("opening run store: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("writing run store: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing run store: %w", err)
	}
	return nil
}

// Load returns the runs of the given sessions, in file order.
func (s RunStore) Load(sessions ...string) ([]model.Run, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading run store: %w", err)
	}
	want := map[string]bool{}
	for _, id := range sessions {
		want[id] = true
	}
	var out []model.Run
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var r model.Run
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("run store line: %w", err)
		}
		if want[r.Session] {
			out = append(out, r)
		}
	}
	return out, sc.Err() //nolint:wrapcheck // a scanner error is already descriptive.
}
