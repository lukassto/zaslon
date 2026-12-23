package grant

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// Reasons of a [PatternError]. They are codes, the caller words them.
const (
	PatternEmpty   = "empty"
	PatternLong    = "too_long"
	PatternShape   = "shape"
	PatternMeta    = "metachar"
	PatternCarrier = "carrier"
	PatternControl = "control"
)

// PatternError says why a command pattern is refused.
type PatternError struct {
	Pattern string
	Reason  string
}

func (e *PatternError) Error() string {
	return fmt.Sprintf("grant: command pattern %q: %s", e.Pattern, e.Reason)
}

// CheckShapePattern cleans and checks a shape pattern: the tool word, one
// plain command word and then literal words, flags and the placeholders of the
// configuration, and nothing else. There is no wildcard and no regular
// expression, a pattern is the shape that the guard computes for a call, so a
// call matches it only when its shape is equal. A shell character, a second
// command, a command that runs other commands (a carrier) and a literal word
// that turns the rest into code are refused.
func (c Config) CheckShapePattern(p string) (string, error) {
	cc := c.Command
	clean := strings.Join(strings.Fields(p), " ")
	switch {
	case clean == "":
		return "", &PatternError{Pattern: p, Reason: PatternEmpty}
	case len(clean) > cc.MaxPatternBytes:
		return "", &PatternError{Pattern: clean[:min(len(clean), 40)], Reason: PatternLong}
	}
	tokens := strings.Split(clean, " ")
	if tokens[0] != cc.ShapeTool || len(tokens) < 2 {
		return "", &PatternError{Pattern: clean, Reason: PatternShape}
	}
	word := tokens[1]
	if strings.ContainsAny(word, cc.Metachars) {
		return "", &PatternError{Pattern: clean, Reason: PatternMeta}
	}
	if !regexp.MustCompile(cc.WordPattern).MatchString(word) {
		return "", &PatternError{Pattern: clean, Reason: PatternShape}
	}
	if slices.Contains(cc.Carriers, word) {
		return "", &PatternError{Pattern: clean, Reason: PatternCarrier}
	}
	for _, t := range tokens[2:] {
		if reason := c.checkToken(t); reason != "" {
			return "", &PatternError{Pattern: clean, Reason: reason}
		}
	}
	return clean, nil
}

// checkToken returns the reason a token after the command word is refused.
func (c Config) checkToken(t string) string {
	cc := c.Command
	if _, ok := cc.Placeholders[t]; ok || regexp.MustCompile(cc.URLPattern).MatchString(t) {
		return ""
	}
	if name, value, has := strings.Cut(t, "="); has {
		if value != valuePlaceholder || !regexp.MustCompile(cc.FlagPattern).MatchString(name) {
			return c.metaOrShape(t)
		}
		return c.carrierWord(name)
	}
	if strings.ContainsAny(t, cc.Metachars) {
		return PatternMeta
	}
	if !regexp.MustCompile(cc.FlagPattern).MatchString(t) && !regexp.MustCompile(cc.WordPattern).MatchString(t) {
		return PatternShape
	}
	return c.carrierWord(t)
}

// valuePlaceholder is the one placeholder a flag may take after "=".
const valuePlaceholder = "<value>"

func (c Config) carrierWord(w string) string {
	if slices.Contains(c.Command.CarrierWords, w) {
		return PatternCarrier
	}
	return ""
}

func (c Config) metaOrShape(t string) string {
	if strings.ContainsAny(strings.ReplaceAll(t, valuePlaceholder, ""), c.Command.Metachars) {
		return PatternMeta
	}
	return PatternShape
}

// CheckExactCommand checks the text of an exact command grant: it is not empty,
// not longer than a pattern may be and has no control character. That the text
// is one plain command is checked by the caller, which has the shell analysis.
func (c Config) CheckExactCommand(cmd string) (string, error) {
	clean := strings.TrimSpace(cmd)
	switch {
	case clean == "":
		return "", &PatternError{Pattern: cmd, Reason: PatternEmpty}
	case len(clean) > c.Command.MaxPatternBytes:
		return "", &PatternError{Pattern: clean[:min(len(clean), 40)], Reason: PatternLong}
	case strings.IndexFunc(clean, unicode.IsControl) >= 0:
		return "", &PatternError{Pattern: clean, Reason: PatternControl}
	}
	return clean, nil
}

// PatternExample turns a shape pattern into a concrete command line that it
// allows, with the example words of the configuration for the placeholders.
func (c Config) PatternExample(p string) string {
	cc := c.Command
	re := regexp.MustCompile(cc.URLPattern)
	tokens := strings.Split(strings.TrimPrefix(p, cc.ShapeTool+" "), " ")
	for i, t := range tokens {
		switch {
		case re.MatchString(t):
			tokens[i] = cc.URLExample + strings.TrimSuffix(strings.TrimPrefix(t, "<url:"), ">") + "/"
		case cc.Placeholders[t] != "":
			tokens[i] = cc.Placeholders[t]
		default:
			for ph, ex := range cc.Placeholders {
				tokens[i] = strings.ReplaceAll(tokens[i], ph, ex)
			}
		}
	}
	return strings.Join(tokens, " ")
}

// CommandQuery is one ask that a command grant may lower.
type CommandQuery struct {
	// Rule is the rule that asks.
	Rule string
	// Project is the project directory of the call.
	Project string
	// Command is the command text of the call, Shape its shape or "" when it
	// has none.
	Command, Shape string
}

// MatchCommand finds the active command grant that covers an ask: same rule,
// same project, and the shape of the call or its exact text equal to the
// pattern. The caller has checked that the setting is on, the verdict is an
// ask, the rule may be lowered and the session is not tainted.
func (c Config) MatchCommand(list []Grant, q CommandQuery, now time.Time) (Grant, bool) {
	if q.Rule == "" {
		return Grant{}, false
	}
	for _, g := range list {
		if g.IsCommand() && g.Active(now) && slices.Contains(g.Rules, q.Rule) && g.inProject(q.Project) && g.matchesText(q) {
			return g, true
		}
	}
	return Grant{}, false
}

// matchesText compares the pattern with the call: the text for an exact grant,
// the shape for any other.
func (g Grant) matchesText(q CommandQuery) bool {
	if g.Exact {
		return strings.TrimSpace(q.Command) == g.Pattern
	}
	return q.Shape != "" && q.Shape == g.Pattern
}

// inProject says whether dir is the project of the grant, in either form of it.
func (g Grant) inProject(dir string) bool {
	if !slashpath.Rooted(dir) {
		return false
	}
	d, _ := slashpath.Resolve(dir, "", "")
	for _, base := range []string{g.Scope.Dir, g.Scope.Real} {
		if base == "" {
			continue
		}
		if b, _ := slashpath.Resolve(base, "", ""); b == d {
			return true
		}
	}
	return false
}
