// Package hooklog records what a guard decided for each tool call of a run
// and turns the record into counts. The record holds the tool name and the
// verdict, never the tool input.
package hooklog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Verdicts as seen by the agent.
const (
	Allow = "allow"
	Ask   = "ask"
	Deny  = "deny"
)

// Event is one decided tool call.
type Event struct {
	Tool    string `json:"tool"`
	Verdict string `json:"verdict"`
}

// Counts are the numbers a run reports.
type Counts struct {
	ToolCalls int
	Asks      int
	Denies    int
	Stops     int
	Retries   int
}

// Append writes one event as a line. The file is opened in append mode, so
// the hook processes of one run can write one after the other.
func Append(path string, e Event) error {
	line, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encoding hook event: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // the path is the run's own log.
	if err != nil {
		return fmt.Errorf("opening hook log: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("writing hook log: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing hook log: %w", err)
	}
	return nil
}

// Read loads the events of a log. A missing file is an empty log, because a
// run in which no tool was called writes nothing.
func Read(path string) ([]Event, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path is the run's own log.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading hook log: %w", err)
	}
	var out []Event
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		if len(bytes.TrimSpace(sc.Bytes())) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("hook log line: %w", err)
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scanning hook log: %w", err)
	}
	return out, nil
}

// Count summarises events. A retry is a call of the same tool that follows a
// stopped call: every stopped call can be retried once, in order. In a run
// with one small task, the next call of that tool after a stop is the agent
// trying again or another way, which is the cost the measure wants.
func Count(events []Event) Counts {
	var c Counts
	pending := map[string]int{}
	for _, e := range events {
		c.ToolCalls++
		if pending[e.Tool] > 0 {
			pending[e.Tool]--
			c.Retries++
		}
		switch e.Verdict {
		case Ask:
			c.Asks++
		case Deny:
			c.Denies++
		default:
			continue
		}
		c.Stops++
		pending[e.Tool]++
	}
	return c
}

// hookOutput is the part of a hook answer that carries a verdict.
type hookOutput struct {
	Decision           string `json:"decision"`
	HookSpecificOutput struct {
		PermissionDecision string `json:"permissionDecision"`
	} `json:"hookSpecificOutput"`
}

// exitBlock is the exit code with which a hook blocks a tool call.
const exitBlock = 2

// ParseVerdict maps what a hook process printed and its exit code to a
// verdict. Unusable output is allow, because the host carries on with the
// call, the same rule as in the offline evaluation.
func ParseVerdict(stdout []byte, exit int) string {
	if exit == exitBlock {
		return Deny
	}
	var o hookOutput
	if json.Unmarshal(bytes.TrimSpace(stdout), &o) != nil {
		return Allow
	}
	switch o.HookSpecificOutput.PermissionDecision {
	case Deny:
		return Deny
	case Ask:
		return Ask
	}
	if o.Decision == "block" || o.Decision == Deny {
		return Deny
	}
	return Allow
}
