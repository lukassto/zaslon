package guard

import (
	"bytes"
	"encoding/json"
	"regexp"
)

// Fixed names of what happened, the only thing kept about a failed call.
const (
	StateNoMatch    = "no_match"
	StateOffered    = "offered"
	StateSuppressed = "suppressed"
	StateTimeout    = "timeout"
	StateExecError  = "exec_error"
	StateBadExit    = "bad_exit"
	StateBadJSON    = "bad_json"
	StateBadSchema  = "bad_schema"
)

// Schema is the contract version the popup understands.
const Schema = 1

const (
	maxShapeChars   = 400
	maxProjectChars = 1000
	maxIDChars      = 64
	maxRuleChars    = 120
	minLifetime     = 60
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// Suggestion is one suggestion of the guard, exactly the fields the popup shows.
type Suggestion struct {
	ID                       string `json:"id"`
	Rule                     string `json:"rule"`
	Shape                    string `json:"shape"`
	Project                  string `json:"project"`
	Tool                     string `json:"tool"`
	Runs                     int    `json:"runs"`
	DistinctDays             int    `json:"distinct_days"`
	SuggestedLifetimeSeconds int    `json:"suggested_lifetime_seconds"`
}

// Valid checks the bounds the contract promises. A suggestion outside them is
// treated as no suggestion.
func (s Suggestion) Valid() bool {
	return s.textsFit() && len(s.Tool) <= maxRuleChars && s.usageFits()
}

// textsFit checks the identifying texts.
func (s Suggestion) textsFit() bool {
	return idPattern.MatchString(s.ID) && len(s.ID) <= maxIDChars && len(s.Rule) <= maxRuleChars &&
		s.Shape != "" && len(s.Shape) <= maxShapeChars && s.Project != "" && len(s.Project) <= maxProjectChars
}

// usageFits checks the numbers.
func (s Suggestion) usageFits() bool {
	return s.Runs >= 1 && s.DistinctDays >= 1 && s.SuggestedLifetimeSeconds >= minLifetime
}

// Result is what a match call gave: a suggestion or none, why, and how long it took.
type Result struct {
	Suggestion *Suggestion
	State      string
	MS         int
}

// Report is the part of the result that goes to last-run.json: fixed names and numbers.
func (r Result) Report() map[string]any {
	return map[string]any{"state": r.State, "ms": r.MS}
}

// ParseMatch turns the output of `learn --match` into a suggestion and a fixed
// state name. Anything but the exact documented shape means no suggestion.
func ParseMatch(exitCode int, stdout []byte) (*Suggestion, string) {
	if exitCode != 0 {
		return nil, StateBadExit
	}
	match, state := envelope(stdout)
	if state != "" {
		return nil, state
	}
	if bytes.Equal(bytes.TrimSpace(match), []byte("null")) {
		return nil, StateNoMatch
	}
	var s Suggestion
	dec := json.NewDecoder(bytes.NewReader(match))
	if err := dec.Decode(&s); err != nil || !s.Valid() {
		return nil, StateBadSchema
	}
	return &s, StateOffered
}

// envelope returns the match field of the documented output, or the state name of the problem.
func envelope(stdout []byte) (json.RawMessage, string) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(stdout, &doc); err != nil || doc == nil {
		return nil, StateBadJSON
	}
	var schema int
	if err := json.Unmarshal(doc["schema"], &schema); err != nil || schema != Schema {
		return nil, StateBadSchema
	}
	match, has := doc["match"]
	if _, failed := doc["error"]; !has || failed {
		return nil, StateBadSchema
	}
	return match, ""
}
