package uidata

import (
	"path"
	"strings"
)

// ProjectOf is the project of a call as the index stores and compares it. The
// audit entry holds the project directory the hook worked out: the root the
// host reports, or the working directory when it reports none. The index adds
// only a lexical clean-up, so "/work/app/", "/work/app/." and "/work//app"
// are one project and a bookmarked filter still finds them. It never touches
// the disk: the index is rebuilt from the log on any machine, and a symlink
// that resolves there must not split or merge projects on another.
// A Windows path keeps its separators, minus the trailing ones. An empty path
// has no project.
func ProjectOf(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if strings.Contains(p, `\`) {
		if trimmed := strings.TrimRight(p, `\/`); trimmed != "" && !strings.HasSuffix(trimmed, ":") {
			return trimmed
		}
		return p
	}
	return path.Clean(p)
}

// projectValues cleans a comma separated list of filter values the same way.
func projectValues(v string) []string {
	vals := strings.Split(v, ",")
	for i, x := range vals {
		vals[i] = ProjectOf(x)
	}
	return vals
}
