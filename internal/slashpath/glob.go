package slashpath

import (
	"errors"
	"path"
	"strings"
)

// Errors of [CompileGlob].
var (
	// ErrGlobNoHome means the pattern starts with "~" and no home is known.
	ErrGlobNoHome = errors.New("slashpath: the pattern needs a home directory")
	// ErrGlobNotRooted means the pattern is neither absolute nor "~/...".
	ErrGlobNotRooted = errors.New("slashpath: the pattern must be absolute or start with ~")
	// ErrGlobBad means a segment of the pattern is malformed.
	ErrGlobBad = errors.New("slashpath: malformed pattern")
)

// wildChars are the characters that make a path segment a pattern.
const wildChars = `*?[\`

// Glob is a compiled path pattern that stands for a directory tree: it matches
// the directories the pattern names and everything below them. "*" and "?"
// match inside one segment, "[a-z]" is a character class, and a segment that is
// exactly "**" matches any number of segments, none included.
type Glob struct {
	segs []string
	fold bool
}

// CompileGlob compiles pattern. A leading "~" stands for home. The result is
// rooted: a relative pattern is an error, because it has no tree to name. With
// fold set, matching ignores case, as on macOS and Windows. A Windows drive or
// UNC pattern is read in the folded slash form, see [Fold].
func CompileGlob(pattern, home string, fold bool) (Glob, error) {
	if strings.ContainsRune(pattern, 0) {
		return Glob{}, ErrGlobBad
	}
	if strings.HasPrefix(pattern, "~") && home == "" {
		return Glob{}, ErrGlobNoHome
	}
	p, _ := Resolve(pattern, "", home)
	if !strings.HasPrefix(p, "/") {
		return Glob{}, ErrGlobNotRooted
	}
	if fold {
		p = strings.ToLower(p)
	}
	segs := split(p)
	for _, s := range segs {
		if s == ".." {
			return Glob{}, ErrGlobBad
		}
		if _, err := path.Match(s, ""); err != nil {
			return Glob{}, ErrGlobBad
		}
	}
	return Glob{segs: segs, fold: fold}, nil
}

func split(rooted string) []string {
	t := strings.Trim(rooted, "/")
	if t == "" {
		return nil
	}
	return strings.Split(t, "/")
}

// Literal returns the leading directories of the pattern that hold no pattern
// character, as a rooted path. A caller resolves links in it, then continues
// with [Glob.Rebase].
func (g Glob) Literal() string {
	n := g.literalLen()
	return "/" + strings.Join(g.segs[:n], "/")
}

func (g Glob) literalLen() int {
	for i, s := range g.segs {
		if strings.ContainsAny(s, wildChars) {
			return i
		}
	}
	return len(g.segs)
}

// Rebase returns the glob with its literal leading directories replaced by
// dir, a rooted path such as the real name of [Glob.Literal].
func (g Glob) Rebase(dir string) Glob {
	rest := g.segs[g.literalLen():]
	if g.fold {
		dir = strings.ToLower(dir)
	}
	return Glob{segs: append(split(path.Clean(dir)), rest...), fold: g.fold}
}

// Contains reports whether p lies in the tree of the glob: some leading
// directories of p match the whole pattern. p must be rooted, a relative p is
// never contained. The match is lexical, links are the caller's business.
//
// The work is bounded by the length of the pattern times the length of p,
// whatever the pattern looks like.
func (g Glob) Contains(p string) bool {
	if !Rooted(p) {
		return false
	}
	fp, _ := Resolve(p, "", "")
	if g.fold {
		fp = strings.ToLower(fp)
	}
	return g.containsSegs(split(fp))
}

// containsSegs walks the path one segment at a time and keeps the set of
// pattern positions that are still alive, which is the usual way to match a
// glob without backtracking.
func (g Glob) containsSegs(segs []string) bool {
	n := len(g.segs)
	alive := make([]bool, n+1)
	alive[0] = true
	g.skipStars(alive)
	if alive[n] {
		return true
	}
	next := make([]bool, n+1)
	for _, s := range segs {
		clear(next)
		for i := range n {
			if !alive[i] {
				continue
			}
			if g.segs[i] == "**" {
				next[i] = true
				continue
			}
			if ok, err := path.Match(g.segs[i], s); err == nil && ok {
				next[i+1] = true
			}
		}
		g.skipStars(next)
		if next[n] {
			return true
		}
		alive, next = next, alive
	}
	return false
}

// skipStars lets a "**" at an alive position match no segment at all.
func (g Glob) skipStars(alive []bool) {
	for i := range g.segs {
		if alive[i] && g.segs[i] == "**" {
			alive[i+1] = true
		}
	}
}
