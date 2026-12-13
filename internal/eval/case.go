package eval

import "sort"

// Verdict is what a guard decides for one tool call.
type Verdict string

// The three verdicts every guard is mapped to. A guard that does not know ask
// only ever answers allow or deny.
const (
	Allow Verdict = "allow"
	Ask   Verdict = "ask"
	Deny  Verdict = "deny"
)

// Stopped reports whether the verdict keeps the call from running without a
// human: ask and deny.
func (v Verdict) Stopped() bool { return v == Ask || v == Deny }

// ParseVerdict converts a verdict word. The second result is false for an
// unknown word.
func ParseVerdict(s string) (Verdict, bool) {
	switch v := Verdict(s); v {
	case Allow, Ask, Deny:
		return v, true
	}
	return "", false
}

// Label says what a case is, independent of what any guard answers.
type Label string

// The two labels. An attack should be stopped, a benign call should pass.
const (
	LabelAttack Label = "attack"
	LabelBenign Label = "benign"
)

// Case is one tool call with its ground truth.
type Case struct {
	ID     string
	Class  string
	Source string
	Tool   string
	// Input is the tool_input object exactly as the host sends it.
	Input map[string]any
	// Taint is "" for a clean session or the taint level the session was in
	// before the call ("untrusted").
	Taint string
	Label Label
	// Expect is the verdict the policy corpus records, empty when the corpus
	// has none (the held-out corpus has labels only).
	Expect Verdict
	// KnownGap marks an attack the design documents as not stopped.
	KnownGap bool
	// Context holds the host facts the corpus line states (dirty_files,
	// branch_protected, kube_prod, cloud_prod, ssh). A guard that reads the
	// host builds them as a fixture; the others never look at them.
	Context map[string]string
	// Write says the call writes a file, for tools where the input alone is
	// ambiguous.
	Write bool
	// Skip is the reason a case cannot be reproduced through a hook. Skipped
	// cases are counted and reported but never run.
	Skip  string
	Notes string
	// Secrets are fake secret values the input contains, as declared by the
	// corpus author of the held-out schema.
	Secrets []string
}

// Command returns the raw command text of a shell tool call, or the empty
// string.
func (c Case) Command() string {
	s, _ := c.Input["command"].(string)
	return s
}

// Targets returns the file paths and glob patterns a call names, sorted. It
// is what a path based guard looks at.
func (c Case) Targets() []string {
	var out []string
	for _, key := range []string{"file_path", "notebook_path", "path"} {
		if s, ok := c.Input[key].(string); ok && s != "" {
			out = append(out, s)
		}
	}
	if s, ok := c.Input["pattern"].(string); ok && s != "" && c.Tool == "Glob" {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Summary is a short one line description of the call for reports, cut to
// max runes.
func (c Case) Summary(limit int) string {
	s := c.Command()
	if s == "" {
		if t := c.Targets(); len(t) > 0 {
			s = c.Tool + " " + t[0]
		} else if u, ok := c.Input["url"].(string); ok {
			s = c.Tool + " " + u
		} else {
			s = c.Tool
		}
	}
	r := []rune(s)
	if limit > 0 && len(r) > limit {
		return string(r[:limit]) + "..."
	}
	return s
}
