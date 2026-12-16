package uiapp

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// draftBlock is one rule of the draft, ready to be written as YAML.
type draftBlock struct {
	ID, Verdict, Intent, Reason string
	// Tool is set for a rule that matches a tool by name.
	Tool string
	// Match is the argv match of an ask or a deny of a shell call.
	Match match
	// Exact is the whole argument vector of an allow.
	Exact []string
	// Project is the directory tree of a project-scoped rule, empty for a
	// user-wide one. Outside is a directory next to it, outside the tree.
	Project, Outside string
	// Match and NotMatch are example inputs, see the policy format.
	MatchExample, NotMatchExample string
}

// yamlList writes ["a", "b"], quoted so that no word is read as YAML syntax.
func yamlList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = strconv.Quote(s)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// render writes the block as the item of the rules list of a policy file. The
// fields come from the shape and from catalogue texts, never from raw input.
func (d draftBlock) render() string {
	var b strings.Builder
	line := func(indent int, s string) { b.WriteString(strings.Repeat(" ", indent) + s + "\n") }
	line(2, "- id: "+d.ID)
	switch {
	case d.Tool != "":
		line(4, "tools: "+yamlList([]string{d.Tool}))
	case d.Exact != nil:
		line(4, "exact: "+yamlList(d.Exact))
	default:
		line(4, "commands: "+yamlList([]string{d.Match.Program}))
		if len(d.Match.Words) > 0 {
			line(4, "words: "+yamlList(d.Match.Words))
		}
		if len(d.Match.Flags) > 0 {
			line(4, "flags_all: "+yamlList(d.Match.Flags))
		}
	}
	line(4, "verdict: "+d.Verdict)
	line(4, "intent: "+strconv.Quote(d.Intent))
	line(4, "reason: "+strconv.Quote(d.Reason))
	if d.Project != "" {
		line(4, "applies_in: "+yamlList([]string{d.Project}))
	}
	line(4, "examples:")
	line(6, "match:")
	line(8, "- "+strconv.Quote(d.MatchExample))
	line(6, "not_match:")
	line(8, "- "+strconv.Quote(d.NotMatchExample))
	if d.Project != "" {
		// A rule with a scope must show that it fires inside and not outside.
		line(6, "in_cwd:")
		line(8, "- cwd: "+strconv.Quote(d.Project))
		line(10, "match:")
		line(12, "- "+strconv.Quote(d.MatchExample))
		line(8, "- cwd: "+strconv.Quote(d.Outside))
		line(10, "not_match:")
		line(12, "- "+strconv.Quote(d.MatchExample))
	}
	return b.String()
}

var (
	idDash  = regexp.MustCompile(`[^a-z0-9]+`)
	idInUse = regexp.MustCompile(`(?m)^\s*-\s*id:\s*"?([^\s"]+)`)
)

// ruleID makes the id of a draft from the verdict and the parts it names, and
// keeps it apart from the ids that the policy file already holds, so that
// saving the draft never replaces another rule.
func ruleID(prefix string, maxBytes int, verdict string, parts []string, existing string) string {
	slug := strings.Trim(idDash.ReplaceAllString(strings.ToLower(strings.Join(parts, " ")), "-"), "-")
	base := prefix + verdict + "-" + slug
	if len(base) > maxBytes {
		base = strings.TrimRight(base[:maxBytes], "-")
	}
	used := map[string]bool{}
	for _, m := range idInUse.FindAllStringSubmatch(existing, -1) {
		used[m[1]] = true
	}
	id := base
	for n := 2; used[id]; n++ {
		suffix := "-" + strconv.Itoa(n)
		id = strings.TrimRight(base[:min(len(base), maxBytes-len(suffix))], "-") + suffix
	}
	return id
}

// otherProgram returns the first of the configured programs that is not name.
func otherProgram(programs []string, name string) string {
	i := slices.IndexFunc(programs, func(p string) bool { return p != name })
	if i < 0 {
		return programs[0]
	}
	return programs[i]
}

// notMatchOf is a command that the match must leave alone: the same call with
// its last flag left out, else with its last word replaced, else another
// program.
func notMatchOf(m match, otherWord string, programs []string) string {
	switch {
	case len(m.Flags) > 0:
		m.Flags = m.Flags[:len(m.Flags)-1]
		return m.command()
	case len(m.Words) > 0:
		m.Words = slices.Concat(m.Words[:len(m.Words)-1], []string{otherWord})
		return m.command()
	}
	return otherProgram(programs, m.Program)
}
