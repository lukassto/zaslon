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

// Events keeps the last event time per session so a reminder window knows
// when Claude Code moved on. The files hold a session id and a time only.
type Events struct {
	dir   string
	clock Clock
}

// NewEvents opens the event store below the state directory.
func NewEvents(stateDir string, clock Clock) Events {
	return Events{dir: filepath.Join(stateDir, eventsDir), clock: clock}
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
	entries, err := os.ReadDir(e.dir)
	if err != nil {
		return
	}
	cutoff := time.Unix(int64(e.clock()), 0).Add(-eventMaxAge)
	for _, entry := range entries {
		if info, err := os.Lstat(filepath.Join(e.dir, entry.Name())); err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(e.dir, entry.Name()))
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
