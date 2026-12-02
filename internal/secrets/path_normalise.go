package secrets

import (
	"path"
	"strings"
)

// normalise lexically cleans an expanded path and classifies its root.
func (m *pathMatcher) normalise(p, home string, unknownRoot bool) pathReading {
	c := pathReading{glob: hasGlob(p)}
	if m.fold {
		p, home = strings.ToLower(p), strings.ToLower(home)
	}
	home = strings.TrimRight(strings.ReplaceAll(home, `\`, "/"), "/")
	p = dropDrive(p)
	abs := strings.HasPrefix(p, "/")
	cleaned := cleanRelative(path.Clean(p), abs)
	if unknownRoot {
		// The path started with a variable we cannot resolve: it may be anywhere.
		c.root, c.segs = rootAny, splitSegs(cleaned)
		return c
	}
	c.root, c.segs = m.classifyRoot(cleaned, home, abs)
	return c
}

// classifyRoot decides where a cleaned path lives: below the home directory,
// below another account's home, below the file system root, or nowhere known.
func (m *pathMatcher) classifyRoot(cleaned, home string, abs bool) (rootKind, []string) {
	switch {
	case cleaned == "~" || strings.HasPrefix(cleaned, "~/"):
		return rootHome, splitSegs(strings.TrimPrefix(cleaned, "~"))
	case home != "" && abs && (cleaned == home || strings.HasPrefix(cleaned, home+"/")):
		return rootHome, splitSegs(cleaned[len(home):])
	case abs:
		return m.absoluteRoot(cleaned)
	}
	return rootAny, splitSegs(cleaned)
}

// dropDrive removes a Windows drive so that C:/Users/x and /Users/x read alike.
func dropDrive(p string) string {
	if len(p) >= 2 && p[1] == ':' && isLetter(p[0]) {
		p = p[2:]
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
	}
	return p
}

// cleanRelative handles what path.Clean leaves in a relative path: leading
// "..", which cannot be resolved without a working directory, are dropped and
// the rest is read as a path of unknown location.
func cleanRelative(cleaned string, abs bool) string {
	if abs {
		return cleaned
	}
	for strings.HasPrefix(cleaned, "../") || cleaned == ".." {
		cleaned = strings.TrimPrefix(strings.TrimPrefix(cleaned, ".."), "/")
	}
	if cleaned == "." {
		return ""
	}
	return cleaned
}

// absoluteRoot classifies an absolute path outside the known home: below some
// other account's home, or below the file system root.
func (m *pathMatcher) absoluteRoot(cleaned string) (rootKind, []string) {
	if segs, ok := m.otherHome(cleaned); ok {
		return rootHome, segs
	}
	return rootAbs, splitSegs(cleaned)
}

// otherHome recognises /Users/x, /home/x, /root and /var/root style homes of
// any account, so another user's credentials match too.
func (m *pathMatcher) otherHome(p string) ([]string, bool) {
	lower := strings.ToLower(p)
	for _, prefix := range m.p.OtherHomes.Prefixes {
		if strings.HasPrefix(lower, prefix) {
			rest := p[len(prefix):]
			if i := strings.IndexByte(rest, '/'); i >= 0 {
				return splitSegs(rest[i:]), true
			}
			return nil, true
		}
	}
	for _, exact := range m.p.OtherHomes.Exact {
		if lower == exact || strings.HasPrefix(lower, exact+"/") {
			return splitSegs(p[len(exact):]), true
		}
	}
	return nil, false
}

func splitSegs(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}
