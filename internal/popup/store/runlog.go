package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Names of the run records.
const (
	// LogFile is the log of the last hook run.
	LogFile = "last-run.json"
	// HistoryFile keeps the last runs, one JSON object per line, newest last.
	HistoryFile = "runs.jsonl"
	historyLock = "runs.lock"
)

// Run is one hook run as last-run.json and runs.jsonl hold it. It holds no
// request text: the call and the session are hashes, the tool is its name.
type Run struct {
	// ID names the run, so the record written before the window opens is replaced by
	// the final one and a run that never ended stays visible as "pending".
	ID          string         `json:"id,omitempty"`
	Timestamp   string         `json:"timestamp"`
	Reason      string         `json:"reason"`
	Behavior    string         `json:"behavior,omitempty"`
	Call        string         `json:"call,omitempty"`
	Session     string         `json:"session,omitempty"`
	Tool        string         `json:"tool,omitempty"`
	Subagent    bool           `json:"subagent,omitempty"`
	Slot        *int           `json:"slot,omitempty"`
	ButtonIndex *int           `json:"button_index"`
	ElapsedMS   int            `json:"elapsed_ms"`
	ExitCode    *int           `json:"osascript_exit_code"`
	Stderr      string         `json:"osascript_stderr"`
	Window      map[string]any `json:"window"`
	Sound       map[string]any `json:"sound"`
	Learn       map[string]any `json:"learn"`
}

// WriteRun overwrites the log with the run, stamped with now, and appends it
// to the history, which keeps the last keep runs. A run is thus never lost to
// the next one, which matters when requests run in parallel.
func WriteRun(dir string, now float64, r Run, keep int) error {
	r.Timestamp = time.Unix(int64(now), 0).UTC().Format("2006-01-02T15:04:05+00:00")
	err := WriteJSON(dir, LogFile, r)
	if herr := appendHistory(dir, r, keep); err == nil {
		err = herr
	}
	return err
}

func appendHistory(dir string, r Run, keep int) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err //nolint:wrapcheck // only the failure is reported
	}
	w := Windows{dir: dir}
	return w.lockedBy(historyLock, func() error {
		lines := historyLines(dir)
		lines = withLine(lines, r.ID, line)
		if keep > 0 && len(lines) > keep {
			lines = lines[len(lines)-keep:]
		}
		return WriteAtomic(dir, HistoryFile, append(bytes.Join(lines, []byte("\n")), '\n'))
	})
}

// withLine adds a run, or replaces the earlier record of the same run.
func withLine(lines [][]byte, id string, line []byte) [][]byte {
	if id != "" {
		for i := len(lines) - 1; i >= 0; i-- {
			var head struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(lines[i], &head) == nil && head.ID == id {
				lines[i] = line
				return lines
			}
		}
	}
	return append(lines, line)
}

// NewRunID is a fresh name for a run, "" when no randomness is available.
func NewRunID() string {
	id, err := newID()
	if err != nil {
		return ""
	}
	return id
}

func historyLines(dir string) [][]byte {
	path := filepath.Join(dir, HistoryFile)
	info, err := os.Lstat(path)
	if err != nil || !Safe(info) {
		return nil
	}
	raw, err := os.ReadFile(path) //nolint:gosec // fixed name inside the private state directory
	if err != nil {
		return nil
	}
	var out [][]byte
	for _, l := range bytes.Split(raw, []byte("\n")) {
		if json.Valid(l) {
			out = append(out, l)
		}
	}
	return out
}

// ReadRun reads the log back; ok is false when there is none.
func ReadRun(dir string) (map[string]any, bool) { return ReadJSON(dir, LogFile) }

// ReadRuns returns the newest n runs of the history, newest first.
func ReadRuns(dir string, n int) []map[string]any {
	lines := historyLines(dir)
	var out []map[string]any
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		var m map[string]any
		if json.Unmarshal(lines[i], &m) == nil && m != nil {
			out = append(out, m)
		}
	}
	return out
}
