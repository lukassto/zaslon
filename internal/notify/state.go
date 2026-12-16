package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"time"
)

// stateVersion is the format of the state file.
const stateVersion = 1

// ChannelState is what the sender remembers about one channel.
type ChannelState struct {
	// LastAt and LastOK describe the last attempt, LastError its failure kind.
	LastAt    time.Time `json:"last_at,omitzero"`
	LastOK    bool      `json:"last_ok,omitempty"`
	LastError ErrorKind `json:"last_error,omitempty"`
	// Dead is set after a permanent failure. A dead channel is skipped until
	// `zaslon notify test` succeeds.
	Dead bool `json:"dead,omitempty"`
	// BlockedUntil is a wait the service asked for.
	BlockedUntil time.Time `json:"blocked_until,omitzero"`
	// Sent are the times of the recent sends, for the rate limit.
	Sent []time.Time `json:"sent,omitempty"`
}

// State is the memory between two flushes, which are separate processes.
type State struct {
	Version  int                     `json:"version"`
	Channels map[string]ChannelState `json:"channels,omitempty"`
	// Dedupe maps kind, rule and project to the last time it was sent.
	Dedupe map[string]time.Time `json:"dedupe,omitempty"`
	// Announced maps the id of a release event to its end, so a release is
	// announced once.
	Announced map[string]time.Time `json:"announced,omitempty"`
	// Digests maps a channel to the slot of the last weekly digest that was
	// queued for it, see [DigestSlot].
	Digests map[string]time.Time `json:"digests,omitempty"`
	// Dropped counts events that were discarded: too old, too many attempts,
	// invalid or unrouted.
	Dropped int `json:"dropped,omitempty"`
	// LastFlush is the time of the last flush that ran.
	LastFlush time.Time `json:"last_flush,omitzero"`
}

// StateStore reads and writes the state file.
type StateStore struct {
	FS   FS
	Path string
	Cfg  Config
}

// Load reads the state. A missing file is an empty state. A damaged file is an
// empty state too and the second result says so: losing the memory can only
// repeat a message, never lose one.
func (s StateStore) Load() (st State, damaged bool) {
	data, err := s.FS.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{Version: stateVersion}, false
	}
	if err != nil || int64(len(data)) > s.Cfg.Limits.StateBytes || json.Unmarshal(data, &st) != nil || st.Version != stateVersion {
		return State{Version: stateVersion}, true
	}
	return st, false
}

// Save writes the state, keeping every list within its bound.
func (s StateStore) Save(st State, now time.Time) error {
	st.Version = stateVersion
	st.prune(s.Cfg, now)
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("notify: encode state: %w", err)
	}
	if err := s.FS.WriteFile(s.Path, data, s.Cfg.Files.FileMode); err != nil {
		return fmt.Errorf("notify: write state: %w", err)
	}
	return nil
}

// prune drops what can no longer matter and caps the maps.
func (st *State) prune(cfg Config, now time.Time) {
	for k, at := range st.Dedupe {
		if now.Sub(at) > cfg.Bounds.Lead.Max {
			delete(st.Dedupe, k)
		}
	}
	for k, end := range st.Announced {
		if end.Before(now) {
			delete(st.Announced, k)
		}
	}
	capOldest(st.Digests, cfg.Limits.StateEntries)
	capOldest(st.Dedupe, cfg.Limits.StateEntries)
	capOldest(st.Announced, cfg.Limits.StateEntries)
	for name, c := range st.Channels {
		if len(c.Sent) > cfg.Bounds.RateMax.Max {
			c.Sent = c.Sent[len(c.Sent)-cfg.Bounds.RateMax.Max:]
			st.Channels[name] = c
		}
	}
}

// capOldest removes the entries with the oldest times above limit.
func capOldest(m map[string]time.Time, limit int) {
	if len(m) <= limit {
		return
	}
	keys := sortedKeys(m)
	sort.SliceStable(keys, func(i, j int) bool { return m[keys[i]].Before(m[keys[j]]) })
	for _, k := range keys[:len(m)-limit] {
		delete(m, k)
	}
}

// StatePath is the state file below the notify directory.
func StatePath(cfg Config, notifyDir string) string { return filepath.Join(notifyDir, cfg.Files.State) }

// Recent returns the sends of a channel inside the window that ends at now.
func (c ChannelState) Recent(now time.Time, window time.Duration) []time.Time {
	var out []time.Time
	for _, t := range c.Sent {
		if now.Sub(t) < window {
			out = append(out, t)
		}
	}
	return out
}
