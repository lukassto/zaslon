package policy

import (
	"regexp"
	"strings"
)

// requiredVarForm matches ${NAME:?}/rest and ${NAME:?message}/rest. The
// message may not hold an expansion, and the rest starts at a slash.
var requiredVarForm = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*:\?[^$` + "`" + `}]*\}(/.+)$`)

// requiredVarSuffix reports ${NAME:?}/static/path: the variable is required, so
// an empty or unset value stops the shell before rm runs and the target cannot
// collapse into an absolute path such as /static/path. Anything else after the
// variable (another expansion, a glob, "..") keeps the target unknown.
func requiredVarSuffix(orig string) bool {
	m := requiredVarForm.FindStringSubmatch(unquote(orig))
	if m == nil || strings.ContainsAny(m[1], "$`*?[{~\\") {
		return false
	}
	for _, seg := range splitSegs(m[1]) {
		if seg == ".." || seg == "." {
			return false
		}
	}
	return len(splitSegs(m[1])) > 0
}
