package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// Names and limits of the ask counter. The counter is a small per-session file
// next to the taint state, so it is read and written under the same lock as
// the other session files and removed with the session.
const (
	// askCountSuffix is the per-session file of the counter. The taint store
	// must list it as a sidecar suffix, and selfprotect lists it as guard state.
	askCountSuffix = ".asks.json"
	// askCountVersion is the format version of the file.
	askCountVersion = 1
	// maxAskRules bounds the rules kept per session. The one that asked
	// longest ago goes first.
	maxAskRules = 200
	// maxAskRuleBytes bounds one rule id. A longer one is not a rule id.
	maxAskRuleBytes = 200
	// maxAskCount stops a count from growing for ever. The notice reads the
	// same from here on.
	maxAskCount = 1_000_000
)

var errAskCount = errors.New("app: the ask counter is damaged")

// askCountFile is the content of the per-session file. The newest rule is
// last.
type askCountFile struct {
	Version int             `json:"version"`
	Rules   []askCountEntry `json:"rules"`
}

type askCountEntry struct {
	Rule  string `json:"rule"`
	Count int    `json:"count"`
}

// SessionAskCounter is an [AskCounter] on the per-session files of a taint
// store.
type SessionAskCounter struct {
	files SessionFiles
}

// NewSessionAskCounter builds the counter on a session file store.
func NewSessionAskCounter(files SessionFiles) *SessionAskCounter {
	return &SessionAskCounter{files: files}
}

var _ AskCounter = (*SessionAskCounter)(nil)

// Bump implements [AskCounter]. A file that this build did not write is an
// error and stays as it is.
func (c *SessionAskCounter) Bump(session, rule string) (int, error) {
	if session == "" || rule == "" || len(rule) > maxAskRuleBytes {
		return 0, errAskCount
	}
	var total int
	err := c.files.UpdateSidecar(session, askCountSuffix, func(old []byte) ([]byte, error) {
		var f askCountFile
		if old != nil {
			var err error
			if f, err = parseAskCount(old); err != nil {
				return nil, err
			}
		}
		f.Version = askCountVersion
		f.Rules, total = bumpRule(f.Rules, rule)
		return json.Marshal(f)
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

func parseAskCount(data []byte) (askCountFile, error) {
	var f askCountFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil || dec.More() {
		return askCountFile{}, errAskCount
	}
	if f.Version != askCountVersion || len(f.Rules) > maxAskRules {
		return askCountFile{}, errAskCount
	}
	for _, e := range f.Rules {
		if e.Rule == "" || len(e.Rule) > maxAskRuleBytes || e.Count < 1 || e.Count > maxAskCount {
			return askCountFile{}, errAskCount
		}
	}
	return f, nil
}

// bumpRule adds one to the rule, moves it to the end and keeps the newest
// maxAskRules. It returns the list and the new total of the rule.
func bumpRule(rules []askCountEntry, rule string) ([]askCountEntry, int) {
	count := 0
	if i := slices.IndexFunc(rules, func(e askCountEntry) bool { return e.Rule == rule }); i >= 0 {
		count = rules[i].Count
		rules = slices.Delete(rules, i, i+1)
	}
	count = min(count+1, maxAskCount)
	rules = append(rules, askCountEntry{Rule: rule, Count: count})
	if len(rules) > maxAskRules {
		rules = rules[len(rules)-maxAskRules:]
	}
	return rules, count
}
