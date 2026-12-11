package policy

import (
	"path"
	"strings"
)

type rootKind int

const (
	rootAny     rootKind = iota // matches at any depth
	rootHome                    // below a home directory, any user's
	rootAbs                     // below the file system root
	rootScratch                 // below the own scratchpad of the call
)

// pathPat is a compiled path glob: "~/x" is below a home directory, "/x" is
// absolute and a pattern without either may sit anywhere. "*" and "?" match
// inside one segment, "**" matches any number of segments including none.
type pathPat struct {
	root rootKind
	segs []string
}

func compilePathPat(p string, fold bool) pathPat {
	var pp pathPat
	switch {
	case strings.HasPrefix(p, scratchPlaceholder):
		pp.root, p = rootScratch, strings.TrimPrefix(strings.TrimPrefix(p, scratchPlaceholder), "/")
	case strings.HasPrefix(p, "~/"):
		pp.root, p = rootHome, p[2:]
	case strings.HasPrefix(p, "/"):
		pp.root, p = rootAbs, p[1:]
	default:
		p = strings.TrimPrefix(p, "**/")
	}
	if fold {
		p = strings.ToLower(p)
	}
	pp.segs = strings.Split(p, "/")
	if pp.root == rootScratch && p == "" {
		pp.segs = nil // the scratchpad itself
	}
	return pp
}

// matchesIn is matches for the call of env. A glob below the placeholder
// matches below the own scratchpad, in every form it has, and never matches
// when the scratchpad is unknown.
func (pp pathPat) matchesIn(abs string, env *pathEnv) bool {
	if pp.root != rootScratch {
		return pp.matches(abs, env.home, env.fold)
	}
	s := env.session()
	if s == nil {
		return false
	}
	if env.fold {
		abs = strings.ToLower(abs)
	}
	segs := splitSegs(abs)
	for _, base := range s.own {
		if env.fold {
			base = strings.ToLower(base)
		}
		if b := splitSegs(base); hasSegPrefix(segs, b) && matchSegs(pp.segs, segs[len(b):]) {
			return true
		}
	}
	return false
}

// matches tests an absolute, cleaned path. home is the user's home directory,
// other users' homes under /home, /Users and /root count as well.
func (pp pathPat) matches(abs, home string, fold bool) bool {
	if fold {
		abs, home = strings.ToLower(abs), strings.ToLower(home)
	}
	segs := splitSegs(abs)
	switch pp.root {
	case rootAbs:
		return matchSegs(pp.segs, segs)
	case rootHome:
		rest, ok := belowHome(segs, home)
		return ok && matchSegs(pp.segs, rest)
	case rootAny:
		return matchAnyDepth(pp.segs, segs)
	default:
		return false
	}
}

func splitSegs(abs string) []string {
	trimmed := strings.Trim(abs, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

// homeParents are the directories whose children are home directories.
func homeParents() []string { return []string{"home", "users"} }

// belowHome returns the segments below a home directory of the path.
func belowHome(segs []string, home string) ([]string, bool) {
	if h := splitSegs(home); len(h) > 0 && hasSegPrefix(segs, h) {
		return segs[len(h):], true
	}
	if len(segs) >= 2 && containsString(homeParents(), segs[0]) {
		return segs[2:], true
	}
	// A folded drive path: /c/Users/<name>/rest.
	if len(segs) >= 3 && isDriveRoot(segs[0]) && containsString(homeParents(), segs[1]) {
		return segs[3:], true
	}
	if len(segs) >= 1 && segs[0] == "root" {
		return segs[1:], true
	}
	return nil, false
}

func hasSegPrefix(segs, prefix []string) bool {
	if len(segs) < len(prefix) {
		return false
	}
	for i, p := range prefix {
		if segs[i] != p {
			return false
		}
	}
	return true
}

func matchSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			return matchAnyDepth(pat[1:], segs)
		}
		if len(segs) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// matchAnyDepth lets "**" swallow zero or more leading segments.
func matchAnyDepth(rest, segs []string) bool {
	for i := 0; i <= len(segs); i++ {
		if matchSegs(rest, segs[i:]) {
			return true
		}
	}
	return false
}

// wildMatch matches s against a pattern where "*" is any run of characters
// (also "/") and "?" is one character. It serves operands and hosts. The
// matching is iterative with one backtrack point, so it runs in O(len(pat) *
// len(s)) even for hostile patterns.
func wildMatch(pat, s string) bool {
	px, sx, star, mark := 0, 0, -1, 0
	for sx < len(s) {
		switch {
		case px < len(pat) && pat[px] == '*':
			star, mark = px, sx
			px++
		case px < len(pat) && (pat[px] == '?' || pat[px] == s[sx]):
			px++
			sx++
		case star >= 0:
			mark++
			px, sx = star+1, mark
		default:
			return false
		}
	}
	return strings.Trim(pat[px:], "*") == ""
}
