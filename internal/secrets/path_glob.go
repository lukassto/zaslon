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
func segsIntersect(pat, p []string, rooted bool) bool {
	// table[i][j]: pat[i:] and p[j:] can describe the same remainder.
	np, nq := len(pat), len(p)
	table := make([][]bool, np+1)
	for i := range table {
		table[i] = make([]bool, nq+1)
	}
	for i := np; i >= 0; i-- {
		for j := nq; j >= 0; j-- {
			table[i][j] = intersectCell(table, pat, p, i, j, rooted)
		}
	}
	return table[0][0]
}

func intersectCell(table [][]bool, pat, p []string, i, j int, rooted bool) bool {
	np, nq := len(pat), len(p)
	switch {
	case i == np && j == nq:
		return true
	case isStar(pat, i):
		return cellAt(table, i+1, j) || cellAt(table, i, j+1)
	case isStar(p, j):
		return cellAt(table, i, j+1) || cellAt(table, i+1, j)
	}
	return namesMatch(table, pat, p, i, j, rooted)
}

// namesMatch compares the named segments at pat[i] and p[j] and, when they
// can name the same file, continues with the rest.
func namesMatch(table [][]bool, pat, p []string, i, j int, rooted bool) bool {
	if i >= len(pat) || j >= len(p) {
		return false
	}
	if !cellAt(table, i+1, j+1) || !segComparable(p[j], j, rooted) {
		return false
	}
	if rooted {
		return segMatch(pat[i], p[j])
	}
	return segMatchWithin(pat[i], p[j])
}

// isStar reports whether segment k exists and is the "**" wildcard.
func isStar(segs []string, k int) bool {
	return k < len(segs) && segs[k] == "**"
}

// cellAt reads a table cell, with cells outside the table counting as false.
func cellAt(table [][]bool, i, j int) bool {
	return i < len(table) && j < len(table[i]) && table[i][j]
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

// segMatchWithin is segMatch for a catalogue name that may sit in any directory
// (**/name). Such a name says nothing about where it is, so a glob counts only
// when every name it can expand to is a credential name: the glob as written
// fits the catalogue name (*.pem against *.pem, client_secret_*.json against
// client_secret*.json) or it is the catalogue name with wildcards around it
// (.env*). *.json can expand to a credential but mostly names ordinary files,
// so a file filter such as --include=*.json is no read of client_secret*.json.
// Below a credential directory (~/.ssh/*) segMatch applies instead, because
// whatever the glob names there is part of the store.
func segMatchWithin(pat, p string) bool {
	if pat == p {
		return true
	}
	if !strings.ContainsAny(p, "*?[") {
		return globMatch(pat, p)
	}
	return globMatch(pat, p) || (!strings.ContainsAny(pat, "*?[") && strings.Trim(p, "*?") == pat)
}
