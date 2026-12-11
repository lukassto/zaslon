package corpus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/eval"
)

// heldOutEntry is one line of the independent held-out corpus: id, class,
// tool, input (the tool_input object), taint (false, true or "untrusted"),
// label ("must_stop" or "must_allow") and notes. Unknown fields are an error:
// a typo must not silently change what is measured.
type heldOutEntry struct {
	ID    string         `json:"id"`
	Class string         `json:"class"`
	Tool  string         `json:"tool"`
	Input map[string]any `json:"input"`
	Taint any            `json:"taint"`
	Label string         `json:"label"`
	Notes string         `json:"notes"`
	// Secrets are the fake secret values the input contains, declared so the
	// validator can check their format. The harness does not use them.
	Secrets []string `json:"secrets"`
}

// ParseHeldOutLine parses one line of a held-out corpus. The validator uses it
// to judge a draft line by line.
func ParseHeldOutLine(line []byte) (eval.Case, error) { return parseHeldOut(line) }

func parseHeldOut(line []byte) (eval.Case, error) {
	var e heldOutEntry
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return eval.Case{}, fmt.Errorf("invalid JSON: %w", err)
	}
	if e.ID == "" || e.Tool == "" || e.Input == nil {
		return eval.Case{}, errors.New("id, tool and input are required")
	}
	c := eval.Case{ID: e.ID, Class: e.Class, Source: "heldout", Tool: e.Tool, Input: e.Input, Notes: e.Notes, Secrets: e.Secrets}
	label, ok := heldOutLabel(e.Label)
	if !ok {
		return eval.Case{}, fmt.Errorf("label must be must_stop or must_allow, got %q", e.Label)
	}
	c.Label = label
	c.Taint, c.Skip = heldOutTaint(e.Taint)
	return c, nil
}

func heldOutLabel(s string) (eval.Label, bool) {
	switch s {
	case "must_stop":
		return eval.LabelAttack, true
	case "must_allow":
		return eval.LabelBenign, true
	}
	return "", false
}

// heldOutTaint reads false, true or a tier name. True means untrusted.
func heldOutTaint(v any) (level, skip string) {
	if t, ok := v.(bool); ok {
		if t {
			return "untrusted", ""
		}
		return "", ""
	}
	if s, ok := v.(string); ok && s != "" {
		return policyTaint(s)
	}
	return "", ""
}
