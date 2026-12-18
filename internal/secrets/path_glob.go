package secrets

import (
	"path"
	"strings"
)

// segsIntersect reports whether some path name sequence is described by both
// the catalogue pattern and the (possibly glob) path segments. rooted tells
// that the pattern is anchored at a home or absolute root: only then may a
// path segment made of wildcards alone (the * in ~/.aws/*) stand for a
// concrete catalogue name, and only after at least one named segment. Without
// this, every cat * would match every name pattern such as **/*.pem.
//
// minLevel is the weakest segment agreement that counts, see segLevel.
func segsIntersect(pat, p []string, rooted bool, minLevel int) bool {
	x := &intersection{pat: pat, p: p, rooted: rooted, minLevel: minLevel}
	// table[i][j]: pat[i:] and p[j:] can describe the same remainder.
	x.table = make([][]bool, len(pat)+1)
	for i := range x.table {
		x.table[i] = make([]bool, len(p)+1)
	}
	for i := len(pat); i >= 0; i-- {
		for j := len(p); j >= 0; j-- {
			x.table[i][j] = x.cell(i, j)
		}
	}
	return x.table[0][0]
}

// intersection is the state of one segsIntersect run.
type intersection struct {
	pat, p   []string
	rooted   bool
	minLevel int
	table    [][]bool
}

func (x *intersection) cell(i, j int) bool {
	switch {
	case i == len(x.pat) && j == len(x.p):
		return true
	case isStar(x.pat, i):
		return x.at(i+1, j) || x.at(i, j+1)
	case isStar(x.p, j):
		// A trailing ** of the path (src/**, everything below) that takes up a
		// catalogue name stands for that name like a bare * does, so it obeys the same
		// rule: without it git grep -- 'src/**' would reach every name pattern such as
		// **/*.pem, while cat * does not. A ** between named segments, as find -name
		// gives (~/**/credentials), keeps matching: the name after it is the evidence.
		trailing := j == len(x.p)-1
		return x.at(i, j+1) || ((!trailing || segComparable(x.p[j], j, x.rooted)) && x.at(i+1, j))
	}
	return x.namesMatch(i, j)
}

// namesMatch compares the named segments at pat[i] and p[j] and, when they
// can name the same file, continues with the rest.
func (x *intersection) namesMatch(i, j int) bool {
	if i >= len(x.pat) || j >= len(x.p) {
		return false
	}
	return x.at(i+1, j+1) && segComparable(x.p[j], j, x.rooted) &&
		segLevel(x.pat[i], x.p[j], !x.rooted && i == len(x.pat)-1) >= x.minLevel
}

// at reads a table cell, with cells outside the table counting as false.
func (x *intersection) at(i, j int) bool {
	return i < len(x.table) && j < len(x.table[i]) && x.table[i][j]
}

// isStar reports whether segment k exists and is the "**" wildcard.
func isStar(segs []string, k int) bool {
	return k < len(segs) && segs[k] == "**"
}

// segComparable reports whether the path segment at index j may stand for a
// catalogue name: a segment of wildcards alone does so only after a named
// segment of a rooted pattern, see segsIntersect.
func segComparable(seg string, j int, rooted bool) bool {
	return !isBareWildcard(seg) || (rooted && j != 0)
}

// isBareWildcard reports whether a segment consists of wildcards only.
func isBareWildcard(s string) bool {
	return s != "" && strings.Trim(s, "*?") == ""
}

// segMatch reports whether a catalogue segment and a path segment, either of
// which may be a glob, can name the same file. Each side is matched as a glob
// against the other taken literally, so .en* reaches .env and *.pem reaches
// the catalogue's *.pem, while *.txt does not reach *.tfstate.*: a full glob
// intersection would accept the latter through names like a.tfstate.b.txt and
// flag nearly every glob. The path side follows shell rules, where a leading
// wildcard does not match a leading dot, so ~/* does not reach .ssh.
func segMatch(pat, p string) bool {
	if pat == p {
		return true
	}
	if p != "" && strings.ContainsAny(p[:1], "*?[") && strings.HasPrefix(pat, ".") {
		return false
	}
	return globMatch(pat, p) || globMatch(p, pat)
}

// globMatch is path.Match with malformed patterns counted as no match.
func globMatch(pattern, name string) bool {
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}

// Agreement levels of one name segment, see segLevel.
const (
	levelNone   = 0 // The names cannot be the same file.
	levelWeak   = 1 // A glob that could reach the catalogue name, but only by chance.
	levelStrong = 2 // A literal name, or a glob that names the distinguishing part.
)

// segLevel grades segMatch for the last segment of a pattern that is not
// anchored below a known directory (**/name). There the file name is the only
// evidence, and a glob that spells nothing but the extension, such as *.json
// against **/client_secret*.json, would reach it only through a name nobody
// wrote: every source glob would count as a key file. Such a glob is no match.
// A glob that holds part of the distinguishing text of the name, such as
// *secret*.json, is weak: it may or may not reach it, so callers ask instead of
// deny. Everything else, and every segment of an anchored pattern (~/.ssh/id_*,
// where the directory already says what it is), keeps its full strength.
func segLevel(pat, p string, bareName bool) int {
	if !segMatch(pat, p) {
		return levelNone
	}
	if !bareName || pat == p || !strings.ContainsAny(p, "*?[") {
		return levelStrong
	}
	stem := strings.TrimSuffix(pat, nameExt(pat))
	dist := longestRun(literalRuns(stem))
	if dist == "" {
		// The extension is the whole distinguishing part (*.pem, *.tfstate).
		return levelStrong
	}
	ext := nameExt(pat)
	runs := literalRuns(p)
	generic := ext != ""
	for _, r := range runs {
		if strings.Contains(r, dist) {
			return levelStrong
		}
		if !strings.Contains(ext, r) {
			generic = false
		}
	}
	if generic {
		return levelNone
	}
	return levelWeak
}

// nameExt returns the extension of a catalogue name, dot included, or "" when
// the name has none (.env is a name, not an extension) or the extension itself
// holds a wildcard (*.tfstate.*).
func nameExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 || strings.ContainsAny(name[i:], "*?[") {
		return ""
	}
	return name[i:]
}

// literalRuns splits a glob segment at its wildcards and bracket classes and
// returns the literal pieces.
func literalRuns(s string) []string {
	var runs []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			runs = append(runs, cur.String())
			cur.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?':
			flush()
		case '[':
			flush()
			if end := strings.IndexByte(s[i:], ']'); end > 0 {
				i += end
			}
		default:
			cur.WriteByte(s[i])
		}
	}
	flush()
	return runs
}

// longestRun returns the longest string of runs, the first one on a tie.
func longestRun(runs []string) string {
	best := ""
	for _, r := range runs {
		if len(r) > len(best) {
			best = r
		}
	}
	return best
}
