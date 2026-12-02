package policy

import (
	"strings"
	"unicode"
)

// andJoin is the shell operator between redirect steps.
const andJoin = " && "

// joinSteps renders steps as one shell line, every word quoted.
func joinSteps(steps [][]string) string {
	parts := make([]string, len(steps))
	for i, st := range steps {
		words := make([]string, len(st))
		for j, w := range st {
			words[j] = quoteWord(w)
		}
		parts[i] = strings.Join(words, " ")
	}
	return strings.Join(parts, andJoin)
}

// quoteWord quotes one word for a POSIX shell. A word of plain characters is
// left as it is, every other word is single-quoted with the quote escaped.
func quoteWord(w string) string {
	if w != "" && strings.IndexFunc(w, func(r rune) bool { return !plainRune(r) }) < 0 {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

func plainRune(r rune) bool {
	return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_@%+=:,./-", r))
}

// safeWord reports whether a word can be quoted without ambiguity: no control
// or invisible characters, no braces and no leading tilde, which a reader could
// mistake for an expansion even though the quotes switch it off.
func safeWord(w string) bool {
	if strings.HasPrefix(w, "~") || strings.ContainsAny(w, "{}") {
		return false
	}
	for _, r := range w {
		if unicode.IsControl(r) || !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}
