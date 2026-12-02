package secrets

import (
	"strings"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// evaluator decides conditions of the command table. It needs the classifier
// only for the credential-name operator.
type evaluator struct {
	cls *classifier
}

// eval reports whether the condition holds for the arguments. spec validation
// guarantees exactly one operator is set.
func (e evaluator) eval(c *spec.Cond, a cmdArgs) bool {
	switch {
	case len(c.All) > 0:
		return e.all(c.All, a)
	case len(c.Any) > 0:
		return e.any(c.Any, a)
	case c.Not != nil:
		return !e.eval(c.Not, a)
	}
	return e.leaf(c, a)
}

func (e evaluator) all(cs []spec.Cond, a cmdArgs) bool {
	for i := range cs {
		if !e.eval(&cs[i], a) {
			return false
		}
	}
	return true
}

func (e evaluator) any(cs []spec.Cond, a cmdArgs) bool {
	for i := range cs {
		if e.eval(&cs[i], a) {
			return true
		}
	}
	return false
}

// leaf evaluates the operators that look at the arguments.
func (e evaluator) leaf(c *spec.Cond, a cmdArgs) bool {
	switch {
	case len(c.Seq) > 0:
		return a.seq(c.Seq)
	case len(c.Words) > 0:
		return a.hasWord(c.Words)
	case len(c.Flags) > 0:
		return a.hasFlag(c.Flags)
	case len(c.Contains) > 0:
		return a.contains(c.Contains)
	case len(c.Format) > 0:
		return formatIn(a.outputFormat(), c.Format)
	case len(c.FirstWord) > 0:
		return len(a.words) > 0 && containsString(c.FirstWord, strings.ToLower(a.words[0]))
	}
	return e.counted(c, a)
}

// counted evaluates the operators on counts and on single words.
func (e evaluator) counted(c *spec.Cond, a cmdArgs) bool {
	switch {
	case c.WordCount != nil:
		return len(a.words) == *c.WordCount
	case c.WordsOver != nil:
		return len(a.words) > *c.WordsOver
	case c.ArgCount != nil:
		return len(a.all) == *c.ArgCount
	case c.WordContains != "":
		return a.anyWord(func(w string) bool { return strings.Contains(w, c.WordContains) })
	case c.WordLacks != "":
		return a.anyWord(func(w string) bool { return !strings.Contains(w, c.WordLacks) })
	case c.WordLettersWith != "":
		return a.anyWord(func(w string) bool { return lettersWith(w, c.WordLettersWith) })
	case c.WordCredentialName:
		return a.anyWord(func(w string) bool { return e.cls.classify(w) != nameOther })
	}
	return false
}

// formatIn reports whether an output format equals one of the wanted formats;
// a wanted format ending in * is a prefix.
func formatIn(format string, want []string) bool {
	for _, w := range want {
		if wordEq(format, w) {
			return true
		}
	}
	return false
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// lettersWith reports whether w is made of ASCII letters only and contains the
// given letter, in the case written. This is how BSD ps spells its modifiers.
func lettersWith(w, letter string) bool {
	if w == "" || !strings.Contains(w, letter) {
		return false
	}
	return strings.Trim(strings.ToLower(w), "abcdefghijklmnopqrstuvwxyz") == ""
}
