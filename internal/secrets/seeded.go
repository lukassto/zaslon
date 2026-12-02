package secrets

import (
	"regexp"
	"sort"
	"strings"
)

// seededMatches runs an anchored pattern at every occurrence of a keyword and
// returns submatch indexes relative to chunk, never overlapping and capped at
// limit like the unseeded search. window is how many bytes after a seed the
// pattern may use. This is how the rules that fire on common words (key,
// token, auth) stay fast: an unanchored RE2 search over 100 KB costs
// milliseconds per rule, an anchored attempt per occurrence costs microseconds.
func seededMatches(re *regexp.Regexp, seeds []string, chunk, lower string, window, limit int) [][]int {
	positions := seedPositions(seeds, lower)
	var out [][]int
	lastEnd := 0
	for _, p := range positions {
		if p < lastEnd {
			continue
		}
		loc := re.FindStringSubmatchIndex(chunk[p:min(len(chunk), p+window)])
		if loc == nil {
			continue
		}
		for i := range loc {
			if loc[i] >= 0 {
				loc[i] += p
			}
		}
		out = append(out, loc)
		lastEnd = loc[1]
		if len(out) == limit {
			break
		}
	}
	return out
}

// seedPositions lists every occurrence of any seed in ascending order.
func seedPositions(seeds []string, lower string) []int {
	var positions []int
	for _, k := range seeds {
		for i := 0; ; {
			j := strings.Index(lower[i:], k)
			if j < 0 {
				break
			}
			positions = append(positions, i+j)
			i += j + 1
		}
	}
	sort.Ints(positions)
	return positions
}
