package store

import "time"

// LogFile is the name of the log of the last hook run.
const LogFile = "last-run.json"

// Run is one hook run as last-run.json holds it. It holds no request text.
type Run struct {
	Timestamp   string         `json:"timestamp"`
	Reason      string         `json:"reason"`
	ButtonIndex *int           `json:"button_index"`
	ElapsedMS   int            `json:"elapsed_ms"`
	ExitCode    *int           `json:"osascript_exit_code"`
	Stderr      string         `json:"osascript_stderr"`
	Window      map[string]any `json:"window"`
	Sound       map[string]any `json:"sound"`
	Learn       map[string]any `json:"learn"`
}

// WriteRun overwrites the log with the run, stamped with now.
func WriteRun(dir string, now float64, r Run) error {
	r.Timestamp = time.Unix(int64(now), 0).UTC().Format("2006-01-02T15:04:05+00:00")
	return WriteJSON(dir, LogFile, r)
}

// ReadRun reads the log back; ok is false when there is none.
func ReadRun(dir string) (map[string]any, bool) { return ReadJSON(dir, LogFile) }
