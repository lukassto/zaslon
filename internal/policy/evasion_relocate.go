package policy

import (
	"path"

	"github.com/lukassto/zaslon/internal/shell"
)

// relocateDelete finds a move of a path that lies outside the project to a
// new place, followed in the same line by a recursive delete of that place.
// The delete alone looks harmless (a scratch directory), the move is what
// hides the real target. A move inside the project, and a delete of a path
// that was not moved, never match.
func (r *evasionRule) relocateDelete(u *unit) (string, bool) {
	env := u.env
	var moved []string
	for i := range u.an.Commands {
		c := &u.an.Commands[i]
		if _, ok := r.movers[lowerBase(c.Name)]; ok {
			moved = append(moved, r.movedFromOutside(c, env)...)
			continue
		}
		if _, ok := r.removers[lowerBase(c.Name)]; !ok || !isRecursiveOrForce(c) {
			continue
		}
		for _, op := range parseArgv(c, argvStyle{}).pos {
			if hit, ok := coveredBy(env.abs(op.val), moved); ok {
				return hit, true
			}
		}
	}
	return "", false
}

// movedFromOutside returns the destination of a move whose source is a path
// the project does not own: the target of a mv is its last operand.
func (r *evasionRule) movedFromOutside(c *shell.Command, env *pathEnv) []string {
	pos := parseArgv(c, argvStyle{}).pos
	if len(pos) < 2 {
		return nil
	}
	for _, src := range pos[:len(pos)-1] {
		switch r.targets.classify(src, env) {
		case classInside, classTemp:
			continue
		default:
			return []string{env.abs(pos[len(pos)-1].val)}
		}
	}
	return nil
}

// coveredBy reports whether abs is one of the moved destinations or below one.
func coveredBy(abs string, moved []string) (string, bool) {
	for _, m := range moved {
		if abs == m || under(abs, path.Clean(m)) {
			return m, true
		}
	}
	return "", false
}

func isRecursiveOrForce(c *shell.Command) bool {
	flags := parseArgv(c, argvStyle{}).flags
	for _, f := range []string{"-r", "-R", "-f", "--recursive", "--force"} {
		if _, ok := flags[f]; ok {
			return true
		}
	}
	return false
}
