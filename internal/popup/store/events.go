package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	eventsDir     = "events"
	callsDir      = "calls"
	eventMaxAge   = 24 * time.Hour
	eventNameLen  = 32
	maxSessionLen = 200
)

// Clock returns the time as seconds since the epoch.
type Clock func() float64

// EventName is the file name for a session: a hash, so no session text becomes a path.
func EventName(session string) string {
	sum := sha256.Sum256([]byte(session))
	return hex.EncodeToString(sum[:])[:eventNameLen] + ".json"
}

// SessionFromJSON returns the session_id of any hook payload, or "".
func SessionFromJSON(raw []byte) string {
	var doc struct {
		SessionID any `json:"session_id"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	s, _ := doc.SessionID.(string)
	r := []rune(s)
	return string(r[:min(len(r), maxSessionLen)])
}

// CallKey names one tool call. The host's tool_use_id is the key; a payload
// without one gets a hash of session, tool and input, which the PermissionRequest
// and the PostToolUse of the same call share. It returns "" when the payload
// names no tool, which is a session level event (Stop and the like).
func CallKey(session, toolUseID, tool string, input map[string]any) string {
	if id := []rune(toolUseID); len(id) > 0 {
		return "id:" + string(id[:min(len(id), maxSessionLen)])
	}
	if tool == "" {
		return ""
	}
	canonical, err := json.Marshal(input) // map keys are sorted, so both sides agree
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(session + "\x00" + tool + "\x00" + string(canonical)))
	return "in:" + hex.EncodeToString(sum[:])
}

// CallFromJSON returns the call key of a hook payload, or "" for a session level event.
func CallFromJSON(raw []byte) string {
	var doc struct {
		SessionID any            `json:"session_id"`
		ToolUseID any            `json:"tool_use_id"`
		ToolName  any            `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	session, _ := doc.SessionID.(string)
	id, _ := doc.ToolUseID.(string)
	tool, _ := doc.ToolName.(string)
	return CallKey(session, id, tool, doc.ToolInput)
}

// Events keeps two kinds of event times, so a reminder window knows when its
// own request moved on. A session file holds the last session level event (the
// turn ended, the person typed); a call file holds the time the tool call of one
// request ran. A call of another request never ends a reminder, because parallel
// requests of one session (subagents share the session id) are still waiting.
// The files hold a key and a time only.
type Events struct {
	dir   string
	calls string
	clock Clock
}

// NewEvents opens the event store below the state directory.
func NewEvents(stateDir string, clock Clock) Events {
	dir := filepath.Join(stateDir, eventsDir)
	return Events{dir: dir, calls: filepath.Join(dir, callsDir), clock: clock}
}

// Now is the time a new request counts its events from.
func (e Events) Now() float64 { return e.clock() }

// PathForCall is the event file of a tool call.
func (e Events) PathForCall(key string) string { return filepath.Join(e.calls, EventName(key)) }

// RecordCall writes the time at which the tool call ran or moved on.
func (e Events) RecordCall(key string) error {
	if err := WriteJSON(e.calls, EventName(key), map[string]any{"call": key, "ts": e.clock()}); err != nil {
		return err
	}
	e.Prune()
	return nil
}

// PathFor is the event file of a session.
func (e Events) PathFor(session string) string { return filepath.Join(e.dir, EventName(session)) }

// Record writes the time of an event for session and returns it.
func (e Events) Record(session string) (float64, error) {
	now := e.clock()
	if err := WriteJSON(e.dir, EventName(session), map[string]any{"session_id": session, "ts": now}); err != nil {
		return 0, err
	}
	e.Prune()
	return now, nil
}

// Prune deletes event files older than a day. Best effort.
func (e Events) Prune() {
	cutoff := time.Unix(int64(e.clock()), 0).Add(-eventMaxAge)
	for _, dir := range []string{e.dir, e.calls} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if info, err := os.Lstat(filepath.Join(dir, entry.Name())); err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
				_ = os.Remove(filepath.Join(dir, entry.Name()))
			}
		}
	}
}

// Summary counts the readable event files and the age of the newest one in
// seconds (-1 when there is none), for doctor.
func (e Events) Summary() (count int, newestAge float64) {
	entries, err := os.ReadDir(e.dir)
	if err != nil {
		return 0, -1
	}
	var newest time.Time
	for _, entry := range entries {
		if info, err := os.Lstat(filepath.Join(e.dir, entry.Name())); err == nil && Safe(info) {
			count++
			if info.ModTime().After(newest) {
				newest = info.ModTime()
			}
		}
	}
	if count == 0 {
		return 0, -1
	}
	return count, e.clock() - float64(newest.UnixNano())/1e9
}
