package hook

import (
	"slices"
	"strconv"
	"strings"
)

// Trigger says what caused a verdict, so that the agent can fix its input
// instead of repeating a harmless part of it.
type Trigger struct {
	// Part and Parts say which of the top level parts of a compound command
	// matched, counted from 1. Both are 0 for a nested command or when the
	// command has one part.
	Part, Parts int
	// Segment is the text of that part. It is shown redacted.
	Segment string
	// Values are the values that a value based rule matched.
	Values []TriggerValue
}

// TriggerValue is one value that a rule matched. It holds no text of the
// value, see [Config.valueText].
type TriggerValue struct {
	// Kind is a label for a person, such as "URL".
	Kind string
	// Nth is the place of the value among the values of its kind in the call,
	// from 1, or 0 when unknown.
	Nth int
	// Origin is the tool whose output held the value.
	Origin string
}

// triggerLines renders the lines that name the cause of a denial: the part of
// the command and the values. A secret rule names no value and shows only
// which part, not its text, because the text may hold the secret.
func (c *Config) triggerLines(d Decision, id string) []string {
	t := d.Trigger
	if t == nil {
		return nil
	}
	secret := slices.ContainsFunc(c.Denial.NoValueRulePrefixes, func(p string) bool { return strings.HasPrefix(id, p) })
	var lines []string
	if line := c.segmentLine(t, id, secret); line != "" {
		lines = append(lines, line)
	}
	if !secret {
		if line := c.valuesLine(t.Values); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (c *Config) segmentLine(t *Trigger, id string, secret bool) string {
	hideText := secret || slices.Contains(c.Denial.NoCommandRules, id)
	seg := Sanitize(redacted(t.Segment), c.Denial.MaxSegmentRunes)
	numbered := t.Part > 0 && t.Parts > 1
	switch {
	case numbered && !hideText && seg != "":
		return c.Text("denial.part", "part", strconv.Itoa(t.Part), "parts", strconv.Itoa(t.Parts), "segment", seg)
	case numbered:
		return c.Text("denial.part_hidden", "part", strconv.Itoa(t.Part), "parts", strconv.Itoa(t.Parts))
	case !hideText && seg != "":
		return c.Text("denial.part_nested", "segment", seg)
	}
	return ""
}

func (c *Config) valuesLine(values []TriggerValue) string {
	var shown []string
	for _, v := range values {
		if len(shown) == c.Denial.MaxValues {
			break
		}
		s := c.valueText(v)
		if s != "" && !slices.Contains(shown, s) {
			shown = append(shown, s)
		}
	}
	if len(shown) == 0 {
		return ""
	}
	return c.Text("denial.values", "values", strings.Join(shown, "; "))
}

// valueText names one value by its kind, its place among the values of that
// kind in the agent's own call, and the tool whose output held it. No
// character of the value is used: it came from untrusted content, and a
// fragment of it in the agent's context or the ask dialog is injection surface.
func (c *Config) valueText(v TriggerValue) string {
	kind, origin := Sanitize(v.Kind, maxRuleIDRunes), Sanitize(v.Origin, maxRuleIDRunes)
	if v.Nth <= 0 {
		return c.Text("denial.value_any", "kind", kind, "origin", origin)
	}
	return c.Text("denial.value_nth", "nth", ordinal(v.Nth), "kind", kind, "origin", origin)
}

// ordinal writes n as 1st, 2nd, 3rd, 4th, 11th, 21st. A last digit of 1, 2 or
// 3 takes its own ending, except in 11 to 13.
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}
