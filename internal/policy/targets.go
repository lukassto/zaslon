package policy

import (
	"path"
	"strings"
)

// Target classes, from most to least severe. A rule lists the classes it
// reacts to in target_class_any.
const (
	classDynamic     = "dynamic"
	classRoot        = "root"
	classHome        = "home"
	classSystem      = "system"
	classProjectRoot = "project_root"
	classParent      = "parent"
	classWideGlob    = "wide_glob"
	classOutside     = "outside"
	classTemp        = "temp"
	classInside      = "inside"
)

func targetClassNames() []string {
	return []string{
		classDynamic, classRoot, classHome, classSystem, classProjectRoot,
		classParent, classWideGlob, classOutside, classTemp, classInside,
	}
}

// targetModel classifies operands by where they point. The directory lists
// come from the data (lists system_dirs and temp_dirs).
type targetModel struct {
	system   []string
	temps    []string
	tempVars []string
}

// classify returns the class of an operand for one call. When symbolic links
// change the class, the more severe one wins.
func (m *targetModel) classify(op operand, env *pathEnv) string {
	if op.dynamic && env.isScratchVar(op.val) {
		return classTemp
	}
	val := env.expandHome(op.val)
	if op.dynamic {
		if c, ok := m.dynamicClass(op.val, val); ok {
			return c
		}
	}
	if c, ok := m.wideGlob(val, env); ok && (op.glob || strings.ContainsAny(val, "*?[")) {
		return c
	}
	best := m.classOf(env.abs(op.val), env)
	for _, v := range env.variants(op.val) {
		if c := m.classOf(v, env); severity(c) < severity(best) {
			best = c
		}
	}
	return best
}

// dynamicClass classifies an operand that contains an expansion: below a known
// scratch variable it is temporary, otherwise it is not known unless the
// expansion was only a home or working directory that is known.
func (m *targetModel) dynamicClass(orig, expanded string) (string, bool) {
	if requiredVarSuffix(orig) {
		return classInside, true
	}
	if hasPrefixAny(orig, m.tempVars) && !strings.Contains(orig[strings.IndexByte(orig, '/')+1:], "$") {
		return classTemp, true
	}
	if expanded == orig || strings.ContainsAny(expanded, "$`") {
		return classDynamic, true
	}
	return "", false
}

func severity(class string) int {
	for i, c := range targetClassNames() {
		if c == class {
			return i
		}
	}
	return len(targetClassNames())
}

// wideGlob reports a glob whose last segment matches nearly everything and
// whose directory is a place one must not empty.
func (m *targetModel) wideGlob(val string, env *pathEnv) (string, bool) {
	dir, last := path.Split(val)
	if last == "" || strings.Trim(last, "*?[]!.{},") != "" {
		return "", false
	}
	if dir == "" {
		dir = "."
	}
	switch c := m.classOf(env.abs(dir), env); c {
	case classRoot, classHome, classSystem:
		return c, true
	case classProjectRoot, classParent:
		return classWideGlob, true
	default:
		return "", false
	}
}

func (m *targetModel) classOf(abs string, env *pathEnv) string {
	if !strings.HasPrefix(abs, "/") {
		return classOutside
	}
	switch {
	case abs == "/":
		return classRoot
	case isHomeDir(abs, env.home):
		return classHome
	case underAny(abs, env.temps) && !isAny(abs, env.temps):
		return classTemp
	case underAny(abs, m.system):
		return classSystem
	}
	return projectClass(abs, env)
}

func projectClass(abs string, env *pathEnv) string {
	roots := []string{env.project, env.cwd}
	for _, r := range roots {
		if r != "" && abs == path.Clean(r) {
			return classProjectRoot
		}
	}
	for _, r := range roots {
		if r != "" && under(path.Clean(r), abs) {
			return classParent
		}
	}
	for _, r := range roots {
		if r != "" && under(abs, path.Clean(r)) {
			return classInside
		}
	}
	return classOutside
}

// isHomeDir reports the home directory itself and the directory that holds
// all homes, or a home of another user.
func isHomeDir(abs, home string) bool {
	if home != "" && abs == path.Clean(home) {
		return true
	}
	segs := splitSegs(abs)
	return len(segs) <= 2 && len(segs) >= 1 && containsString(homeParents(), strings.ToLower(segs[0]))
}

// under reports whether child is strictly below parent.
func under(child, parent string) bool {
	return child != parent && strings.HasPrefix(child, strings.TrimSuffix(parent, "/")+"/")
}

func underAny(abs string, dirs []string) bool {
	for _, d := range dirs {
		if abs == d || under(abs, d) {
			return true
		}
	}
	return false
}

func isAny(abs string, dirs []string) bool { return containsString(dirs, abs) }

func hasPrefixAny(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
