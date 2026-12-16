package uiapp

import (
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// searchWord is a word of the question or one of its synonyms. Via is the word
// of the question that a synonym stands for, empty for a word that was typed.
type searchWord struct {
	Term, Via string
}

// Scores of a match: a typed word counts more than a synonym.
const (
	typedScore   = 2
	synonymScore = 1
)

// isTermByte tells the bytes that make up a word: letters, digits and the
// signs that file names and flags use.
func isTermByte(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-'
}

// searchTerms splits what a person typed into lower-case words of at least min bytes.
func searchTerms(text string, minBytes int) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !isTermByte(r) }) {
		if len(w) >= minBytes {
			out = append(out, w)
		}
	}
	return out
}

// expandTerms adds the synonyms of every typed word, once each, after the
// typed words. The synonyms of a synonym are not followed.
func expandTerms(typed []string, synonyms map[string][]string) []searchWord {
	out := make([]searchWord, 0, len(typed))
	seen := map[string]bool{}
	for _, t := range typed {
		out = append(out, searchWord{Term: t})
		seen[t] = true
	}
	for _, t := range typed {
		for _, x := range synonyms[t] {
			if !seen[x] {
				seen[x] = true
				out = append(out, searchWord{Term: x, Via: t})
			}
		}
	}
	return out
}

// rankedRule is a rule that the words match, with the words that matched.
type rankedRule struct {
	Rule    uiapi.RuleInfo
	Score   int
	Matched []searchWord
}

// rankRules keeps the rules whose id, summary or pack holds a word, the best
// match first. Rules with the same score keep the order of the rule list.
func rankRules(words []searchWord, rules []uiapi.RuleInfo) []rankedRule {
	var out []rankedRule
	for _, r := range rules {
		hay := strings.ToLower(r.ID + " " + r.Summary + " " + r.Pack)
		m := rankedRule{Rule: r}
		for _, w := range words {
			if !strings.Contains(hay, w.Term) {
				continue
			}
			m.Matched = append(m.Matched, w)
			if w.Via == "" {
				m.Score += typedScore
			} else {
				m.Score += synonymScore
			}
		}
		if m.Score > 0 {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// termsOf lists the words, for the full-text query.
func termsOf(words []searchWord) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = w.Term
	}
	return out
}
