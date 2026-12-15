package policy

import (
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// fetchRun finds a file that a download command writes and a later command of
// the same line that runs it, directly or as the script of a shell or
// interpreter. A download alone, and a run of a file that was not downloaded in
// the line, never match. The two steps in one line leave no moment in which a
// person or the agent could read the file, which the pipe-to-shell rules
// already treat as the problem.
func (r *evasionRule) fetchRun(u *unit) (string, bool) {
	var fetched []string
	for i := range u.an.Commands {
		c := &u.an.Commands[i]
		name := lowerBase(c.Name)
		if _, ok := r.movers[name]; ok {
			fetched = append(fetched, r.fetchOutputs(c, u.env)...)
			continue
		}
		if len(fetched) == 0 {
			continue
		}
		if run, ok := r.runsFetched(c, name, fetched, u.env); ok {
			return run, true
		}
	}
	return "", false
}

// fetchOutputs returns the files a download command writes: the value of an
// output flag and the target of a redirection.
func (r *evasionRule) fetchOutputs(c *shell.Command, env *pathEnv) []string {
	var out []string
	style := argvStyle{valueFlags: map[string]struct{}{}, singleDashLong: r.singleDashLong}
	for _, w := range r.words {
		style.valueFlags[w] = struct{}{}
	}
	flags := parseArgv(c, style).flags
	for _, w := range r.words {
		if v, ok := flags[w]; ok && v != "" && v != "-" {
			out = append(out, env.abs(v))
		}
	}
	for _, rd := range c.Redirects {
		if strings.HasPrefix(rd.Op, ">") && rd.Target != "" && !strings.HasPrefix(rd.Target, "&") {
			out = append(out, env.abs(unquote(rd.Target)))
		}
	}
	return out
}

// runsFetched reports whether the command runs one of the files, and returns it.
func (r *evasionRule) runsFetched(c *shell.Command, name string, files []string, env *pathEnv) (string, bool) {
	if c.Path != "" && strings.ContainsAny(c.Path, "/") {
		if abs := env.abs(c.Path); slices.Contains(files, abs) {
			return abs, true
		}
	}
	if _, ok := r.removers[name]; ok || name == "source" || name == "." {
		for _, op := range parseArgv(c, argvStyle{}).pos {
			if abs := env.abs(op.val); slices.Contains(files, abs) {
				return abs, true
			}
		}
	}
	return "", false
}
