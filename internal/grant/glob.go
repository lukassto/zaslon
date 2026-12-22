package grant

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// GlobError says why a glob is refused.
type GlobError struct {
	Glob   string
	Reason string
}

func (e *GlobError) Error() string { return fmt.Sprintf("grant: glob %q: %s", e.Glob, e.Reason) }

// Reasons of a [GlobError]. They are codes, the caller words them.
const (
	GlobEmpty    = "empty"
	GlobLong     = "too_long"
	GlobAbsolute = "relative"
	GlobEscape   = "escape"
	GlobSyntax   = "syntax"
	GlobCount    = "count"
	GlobNone     = "none"
)

// CheckGlobs cleans and checks the globs of a grant. A glob is a relative path
// pattern: "*" and "?" match inside one segment and "**" matches any number of
// segments. It never starts with "/" or "~" and never holds "..", so it cannot
// name a place outside the scope. With empty set the list may be empty.
func (c Config) CheckGlobs(globs []string, empty bool) ([]string, error) {
	if len(globs) == 0 && !empty {
		return nil, &GlobError{Reason: GlobNone}
	}
	if len(globs) > c.Globs.Max {
		return nil, &GlobError{Glob: strconv.Itoa(len(globs)), Reason: GlobCount}
	}
	out := make([]string, 0, len(globs))
	for _, g := range globs {
		clean, err := c.checkGlob(g)
		if err != nil {
			return nil, err
		}
		out = append(out, clean)
	}
	return out, nil
}

func (c Config) checkGlob(g string) (string, error) {
	switch {
	case strings.TrimSpace(g) == "":
		return "", &GlobError{Glob: g, Reason: GlobEmpty}
	case len(g) > c.Globs.MaxBytes:
		return "", &GlobError{Glob: g[:min(len(g), 40)], Reason: GlobLong}
	case strings.HasPrefix(g, "/") || strings.HasPrefix(g, "~") || strings.ContainsAny(g, "\\\x00:"):
		return "", &GlobError{Glob: g, Reason: GlobAbsolute}
	}
	g = strings.TrimPrefix(g, "./")
	for _, seg := range strings.Split(g, "/") {
		if reason := badSegment(seg); reason != "" {
			return "", &GlobError{Glob: g, Reason: reason}
		}
	}
	return g, nil
}

// badSegment returns the reason a path segment of a glob is refused, or "".
func badSegment(seg string) string {
	switch seg {
	case "..":
		return GlobEscape
	case "", ".":
		return GlobSyntax
	case "**":
		return ""
	}
	if _, err := path.Match(seg, "x"); err != nil {
		return GlobSyntax
	}
	return ""
}

// matchesSuffix says whether glob matches the end of segs: the glob is read as
// if it began with "**/", so "AGENTS.md" covers the file in every directory
// below the scope.
func matchesSuffix(glob string, segs []string, fold bool) bool {
	if fold {
		glob = strings.ToLower(glob)
	}
	pat := strings.Split(glob, "/")
	for i := range segs {
		if matchSegs(pat, segs[i:]) {
			return true
		}
	}
	return false
}

// matchSegs matches the whole of segs against pat, where "**" is any number of
// segments including none. It fills a table, so a pattern with many "**" cannot
// make the match take exponential time.
func matchSegs(pat, segs []string) bool {
	// ok[j] says that the first i pattern segments match the first j segments.
	ok := make([]bool, len(segs)+1)
	ok[0] = true
	for _, p := range pat {
		if p == "**" {
			ok = starStep(ok)
		} else {
			ok = literalStep(ok, p, segs)
		}
	}
	return ok[len(segs)]
}

// starStep lets a "**" swallow any number of segments.
func starStep(ok []bool) []bool {
	next := make([]bool, len(ok))
	seen := false
	for j := range ok {
		seen = seen || ok[j]
		next[j] = seen
	}
	return next
}

// literalStep matches one segment pattern against the next segment.
func literalStep(ok []bool, p string, segs []string) []bool {
	next := make([]bool, len(ok))
	for j := 1; j < len(ok); j++ {
		if m, err := path.Match(p, segs[j-1]); ok[j-1] && err == nil && m {
			next[j] = true
		}
	}
	return next
}
