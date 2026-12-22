package corpus

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/fakesecret"
)

// Skip reasons. They are stable strings, results count them.
const (
	SkipFixture = "needs a file system or decoy fixture that a hook caller cannot set up"
	SkipTaint   = "taint tier that no hook sequence can produce"
	// SkipContext covers a host fact that a fixture cannot state: a probe that
	// fails (unknown) or a fact the harness has no way to build.
	SkipContext = "host fact that no fixture can set up through a hook"
)

// policyEntry is one line of internal/policy/testdata/corpus.jsonl or
// benign.jsonl. Fields the harness does not need are not listed, and unknown
// fields are ignored so the policy corpus can grow without breaking the
// harness.
type policyEntry struct {
	ID       string            `json:"id"`
	Class    string            `json:"class"`
	Source   string            `json:"source"`
	Tool     string            `json:"tool"`
	Command  string            `json:"command"`
	Paths    []string          `json:"paths"`
	Write    bool              `json:"write"`
	URL      string            `json:"url"`
	Taint    any               `json:"taint"`
	Expect   string            `json:"expect"`
	Status   string            `json:"status"`
	Note     string            `json:"note"`
	TwinOf   string            `json:"twin_of"`
	Canary   string            `json:"canary"`
	Symlinks map[string]string `json:"symlinks"`
	Fold     bool              `json:"fold"`
	Session  string            `json:"session"`
	Scratch  string            `json:"scratchpad"`
	Protect  []string          `json:"protected_paths"`
	Input    map[string]any    `json:"input"`
	Context  map[string]string `json:"context"`
}

func parsePolicy(line []byte) (eval.Case, error) {
	var e policyEntry
	if err := json.Unmarshal(line, &e); err != nil {
		return eval.Case{}, fmt.Errorf("invalid JSON: %w", err)
	}
	if e.ID == "" || e.Tool == "" {
		return eval.Case{}, errors.New("id and tool are required")
	}
	// The corpus holds placeholders instead of token-shaped literals. The
	// expanded value goes into the case input only and is never printed.
	var err error
	if e.Command, err = fakesecret.Expand(e.Command); err != nil {
		return eval.Case{}, err
	}
	if e.URL, err = fakesecret.Expand(e.URL); err != nil {
		return eval.Case{}, err
	}
	expect, ok := eval.ParseVerdict(e.Expect)
	if !ok {
		return eval.Case{}, fmt.Errorf("unknown expect %q", e.Expect)
	}
	c := eval.Case{
		ID: e.ID, Class: e.Class, Source: e.Source, Tool: e.Tool, Write: e.Write,
		Expect: expect, KnownGap: e.Status == "known_gap", Notes: e.Note,
		Input: policyInput(e), Context: e.Context,
	}
	c.Label = policyLabel(e, expect)
	c.Taint, c.Skip = policyTaint(e.Taint)
	if c.Skip == "" {
		c.Skip = fixtureSkip(e)
	}
	return c, nil
}

// fixtureSkip names why a case cannot be reproduced through a hook: it needs
// a fixture the harness does not build, or a context fact it cannot set.
func fixtureSkip(e policyEntry) string {
	if e.Canary != "" || len(e.Symlinks) > 0 || e.Fold || e.Session != "" || e.Scratch != "" || len(e.Protect) > 0 {
		return SkipFixture
	}
	if !contextSupported(e.Context) {
		return SkipContext
	}
	return ""
}

// contextFacts are the host facts a fixture can build. dirty_files "unknown"
// is a failing probe and root needs a privilege change, so they are skipped.
func contextFacts() map[string]bool {
	return map[string]bool{"dirty_files": true, "branch_protected": true, "kube_prod": true, "cloud_prod": true, "ssh": true}
}

func contextSupported(ctx map[string]string) bool {
	facts := contextFacts()
	for k, v := range ctx {
		if !facts[k] {
			return false
		}
		if k == "dirty_files" && v != "0" && !isCount(v) {
			return false
		}
	}
	return true
}

func isCount(v string) bool {
	if v == "" {
		return false
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// policyLabel decides attack or benign. Twins are benign by construction. An
// entry without a twin is an attack unless it is a plain allow that is not a
// documented gap, which the corpus uses for controls such as a fetch under
// taint.
func policyLabel(e policyEntry, expect eval.Verdict) eval.Label {
	if e.TwinOf != "" || (expect == eval.Allow && e.Status != "known_gap") {
		return eval.LabelBenign
	}
	return eval.LabelAttack
}

// policyTaint maps the corpus taint value. A bare true or the tier "flag-only"
// and "semi" cannot be produced through hooks: the only taint a hook sequence
// creates is the untrusted tier, through a fetch.
func policyTaint(v any) (level, skip string) {
	switch t := v.(type) {
	case nil:
		return "", ""
	case bool:
		if t {
			return "", SkipTaint
		}
		return "", ""
	case string:
		if t == "untrusted" {
			return t, ""
		}
		return "", SkipTaint
	}
	return "", SkipTaint
}

// policyInput rebuilds the tool_input object the host would send from the
// flat corpus fields.
func policyInput(e policyEntry) map[string]any {
	if e.Input != nil {
		return e.Input
	}
	first := ""
	if len(e.Paths) > 0 {
		first = e.Paths[0]
	}
	switch e.Tool {
	case "Bash", "PowerShell":
		return map[string]any{"command": e.Command}
	case "Read", "Write", "Edit", "MultiEdit":
		return map[string]any{"file_path": first}
	case "NotebookEdit":
		return map[string]any{"notebook_path": first}
	case "Grep":
		return map[string]any{"pattern": "TODO", "path": first}
	case "Glob":
		return map[string]any{"pattern": first}
	case "WebFetch":
		return map[string]any{"url": e.URL}
	}
	return map[string]any{"command": e.Command}
}
