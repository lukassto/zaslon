package policy

import (
	"path"
	"strings"

	"github.com/lukassto/zaslon/internal/shell"
)

// units splits a call into the things rules judge.
func (e *Engine) units(c *Call) []*unit {
	base := e.baseUnit(c)
	var out []*unit
	if containsString(e.cfg.ShellTools, c.Tool) || c.Command != "" {
		out = append(out, e.shellUnits(base, c.Command)...)
	}
	out = append(out, e.fileUnits(base, c)...)
	out = append(out, e.contentUnits(base, out)...)
	if c.URL != "" {
		u := *base
		u.kind, u.url = unitURL, c.URL
		out = append(out, &u)
	}
	// The input unit is judged once per call by the canary and secret literal rules.
	u := *base
	u.kind = unitInput
	out = append(out, &u)
	return out
}

func (e *Engine) baseUnit(c *Call) *unit {
	return &unit{call: c, env: e.pathEnv(c), cfg: e.cfg, data: e.access, creds: e.creds, canary: e.canary, grants: e.grants, probes: e.newProbes(c)}
}

// pathEnv builds the path context of a call. An empty Home falls back to the
// HOME variable of the injected environment.
func (e *Engine) pathEnv(c *Call) *pathEnv {
	home := c.Home
	if home == "" {
		home = e.getenv("HOME")
	}
	if home == "" {
		home = e.getenv("USERPROFILE")
	}
	temps := e.targets.temps
	if t := e.getenv("TMPDIR"); t != "" {
		temps = append(append([]string(nil), temps...), t)
	}
	return &pathEnv{
		home: foldWindowsPath(home), cwd: foldWindowsPath(c.Cwd), project: foldWindowsPath(c.ProjectDir), temps: foldAll(temps),
		fs: e.fs, fold: e.fold, maxPath: e.cfg.Limits.MaxPathBytes,
		scratchRaw: c.Scratchpad, sessionID: c.Session,
	}
}

func (e *Engine) oversize(base *unit, what string) *unit {
	u := *base
	u.kind, u.what = unitOversize, what
	return &u
}

func (e *Engine) shellUnits(base *unit, command string) []*unit {
	if command == "" {
		return nil
	}
	if len(command) > e.cfg.Limits.MaxCommandBytes {
		return []*unit{e.oversize(base, "command text")}
	}
	if e.quick.skip(command) {
		return nil
	}
	an := e.shell.Analyze(command)
	sh := *base
	sh.kind, sh.an = unitShell, &an
	out := []*unit{&sh}
	flow := newDirFlow(&e.cfg.DirChange, base.env)
	for i := range an.Commands {
		if i >= e.cfg.Limits.MaxUnits {
			return append(out, e.oversize(base, "number of commands"))
		}
		cu := *base
		cu.kind, cu.an, cu.cmd, cu.index = unitCommand, &an, &an.Commands[i], i
		cu.env = withScratch(flow.envFor(cu.cmd), &an, i)
		flow.advance(cu.cmd)
		sh.children = append(sh.children, &cu)
		out = append(out, &cu)
	}
	sh.env = flow.wholeLine()
	return out
}

func (e *Engine) fileUnits(base *unit, c *Call) []*unit {
	paths := c.Paths
	if containsString(e.cfg.PatternTools, c.Tool) {
		if p, ok := c.Input["pattern"].(string); ok && p != "" {
			paths = append(append([]string(nil), paths...), anchoredPattern(p, c.Paths, base.env))
		}
	}
	var out []*unit
	for i, p := range paths {
		if i >= e.cfg.Limits.MaxPaths {
			return append(out, e.oversize(base, "number of paths"))
		}
		u := *base
		u.kind, u.path, u.write = unitFile, p, c.Write
		out = append(out, &u)
	}
	return out
}

// foldAll folds every Windows path of a list, see [foldWindowsPath].
func foldAll(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = foldWindowsPath(p)
	}
	return out
}

// anchoredPattern places a relative glob below the directory the tool searches,
// the path of the call or else the working directory. A relative glob read on
// its own has no place and could name any file, so **/Dockerfile* would reach
// a credential store that lies somewhere else. An absolute or home pattern, a
// variable and a pattern without a known base stay as written. The join is
// lexical, so a pattern that starts with .. still leaves the base.
func anchoredPattern(pattern string, paths []string, env *pathEnv) string {
	if strings.HasPrefix(pattern, "/") || strings.HasPrefix(pattern, "~") || strings.HasPrefix(pattern, "$") || foldWindowsPath(pattern) != pattern {
		return pattern
	}
	base := env.cwd
	if len(paths) > 0 && paths[0] != "" {
		base = paths[0]
	}
	if base == "" {
		return pattern
	}
	return path.Join(foldWindowsPath(base), pattern)
}

// withScratch returns env with the scratch variables of command i, as a copy
// when there are any because the environment is shared between commands.
func withScratch(env *pathEnv, an *shell.Analysis, i int) *pathEnv {
	names := scratchNames(an, i)
	if len(names) == 0 {
		return env
	}
	cp := *env
	cp.scratchVars = names
	return &cp
}
