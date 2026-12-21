package provenance

import (
	"strings"
	"unicode"
)

// kindToken is the fingerprint domain of the words of a prompt. It is not a
// [Kind] of a value, so no extracted value can collide with it.
const kindToken Kind = "token"

// words cuts text into lower case words at white space and at the separator
// characters, and keeps the distinct ones of at least shortest bytes. The same cut
// is applied to the prompt and to the value that is compared with it.
func words(text, separators string, shortest int) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(separators, r)
	})
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.Trim(p, ".!?*#"))
		if len(p) < shortest || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
