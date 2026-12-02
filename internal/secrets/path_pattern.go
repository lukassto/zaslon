package secrets

import "strings"

// pathPattern is a glob over path segments: root plus segments, where the
// segment "**" matches any number of segments.
type pathPattern struct {
	root rootKind
	segs []string
	// lsegs is segs lower-cased, used on case-insensitive file systems.
	lsegs []string
}

type rootKind int

const (
	rootAny  rootKind = iota // May start at any depth (**/name) or at an unknown directory.
	rootHome                 // Below a home directory.
	rootAbs                  // Below the file system root.
)

// compilePathPattern turns "~/.aws/credentials", "/etc/shadow" or "**/.env"
// into a pattern. Case is kept as written; matching compares lower-cased
// segments on both sides when the file system is case-insensitive.
func compilePathPattern(p string) pathPattern {
	var pt pathPattern
	switch {
	case strings.HasPrefix(p, "~/"):
		pt.root, p = rootHome, p[2:]
	case strings.HasPrefix(p, "/"):
		pt.root, p = rootAbs, p[1:]
	default:
		pt.root = rootAny
		p = strings.TrimPrefix(p, "**/")
	}
	pt.segs = strings.Split(p, "/")
	if pt.root == rootAny {
		pt.segs = append([]string{"**"}, pt.segs...)
	}
	pt.lsegs = lowerAll(pt.segs)
	return pt
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}
