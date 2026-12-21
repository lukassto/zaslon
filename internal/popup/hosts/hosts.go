package hosts

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/popup/conf"
)

// Open is an action the window may run after a click or a key: argument lists, run
// one after the other without a shell, each program an absolute path.
type Open struct {
	// Kind is conf.LabelSession (the exact session) or conf.LabelApp (only the app).
	Kind      string            `json:"kind"`
	Steps     [][]string        `json:"steps"`
	Env       map[string]string `json:"env"`
	TimeoutMS int               `json:"timeout_ms"`
}

// Host is the app that runs Claude Code. Open is nil when nothing can be done for it.
type Host struct {
	Key  string
	Name string
	Open *Open
}

// Input is what the hook knows about the request.
type Input struct {
	SessionID string
	// ProjectDir is the folder the session was started in, already checked by [SessionRoot].
	ProjectDir string
}

// Resolver finds the host. Getenv reads the hook's environment, Executable says
// whether a path is an existing executable file.
type Resolver struct {
	Cfg        conf.Hosts
	Getenv     func(string) string
	Executable func(string) bool
}

var placeholder = regexp.MustCompile(`\{([a-z_]+)\}`)

// Resolve returns the host of the hook's environment and its prepared action. A
// zero Host means the app is not known.
func (r Resolver) Resolve(in Input, openSession bool) Host {
	key, app, ok := r.match()
	if !ok {
		return Host{}
	}
	host := Host{Key: key, Name: app.Name}
	if !openSession {
		return host
	}
	values := r.values(app, in)
	for _, name := range app.Actions {
		if open := r.prepare(r.Cfg.Actions[name], values); open != nil {
			host.Open = open
			break
		}
	}
	return host
}

// match picks the row: tests are or-ed, the highest rank wins, ties go to the key.
func (r Resolver) match() (string, conf.HostApp, bool) {
	keys := make([]string, 0, len(r.Cfg.Apps))
	for k, app := range r.Cfg.Apps {
		if r.matches(app) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", conf.HostApp{}, false
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(r.Cfg.Apps[b].Rank, r.Cfg.Apps[a].Rank), strings.Compare(a, b))
	})
	return keys[0], r.Cfg.Apps[keys[0]], true
}

func (r Resolver) matches(app conf.HostApp) bool {
	if app.Strict && app.BundleID != "" {
		if own := r.Getenv(r.Cfg.BundleEnv); own != "" && own != app.BundleID {
			return false
		}
	}
	for _, m := range app.Match {
		v := r.Getenv(m.Var)
		switch {
		case m.Set && v != "", m.Equals != "" && v == m.Equals, m.Prefix != "" && strings.HasPrefix(v, m.Prefix):
			return true
		}
	}
	return false
}

// values holds every placeholder that has a valid value now.
func (r Resolver) values(app conf.HostApp, in Input) map[string]string {
	v := map[string]string{}
	if app.BundleID != "" && conf.ValidBundleID(app.BundleID) {
		v["bundle_id"] = app.BundleID
	}
	if app.Scheme != "" {
		v["scheme"] = app.Scheme
	}
	if dir, ok := Cwd(in.ProjectDir); ok {
		v["project_dir"] = dir
	}
	if id, ok := SessionID(in.SessionID); ok {
		v["session_id"] = id
	}
	if id, ok := SessionUUID(in.SessionID); ok {
		v["session_uuid"] = id
	}
	if pane, ok := PaneID(r.Getenv(r.Cfg.PaneEnv)); ok {
		v["pane_id"] = pane
	}
	if guid, ok := ItermGUID(r.Getenv(r.Cfg.ItermEnv)); ok {
		v["iterm_guid"] = guid
	}
	return v
}

// prepare fills the steps of an action, or returns nil when a value or the program is missing.
func (r Resolver) prepare(a conf.HostAction, values map[string]string) *Open {
	if len(a.Steps) == 0 {
		return nil
	}
	vals := values
	if len(a.Programs) > 0 {
		program := r.firstExecutable(a.Programs)
		if program == "" {
			return nil
		}
		vals = map[string]string{"program": program}
		maps.Copy(vals, values)
	}
	steps := make([][]string, 0, len(a.Steps))
	for _, step := range a.Steps {
		out, ok := fillStep(step, vals)
		if !ok {
			return nil
		}
		steps = append(steps, out)
	}
	return &Open{Kind: a.Label, Steps: steps, Env: r.env(), TimeoutMS: r.Cfg.ActionTimeoutMS}
}

func (r Resolver) firstExecutable(candidates []string) string {
	if r.Executable == nil {
		return ""
	}
	for _, p := range candidates {
		if r.Executable(p) {
			return p
		}
	}
	return ""
}

// fillStep fills one argument list. The program must come out as an absolute path.
func fillStep(step []string, values map[string]string) ([]string, bool) {
	out := make([]string, 0, len(step))
	for _, arg := range step {
		filled, ok := fill(arg, values)
		if !ok {
			return nil, false
		}
		out = append(out, filled)
	}
	return out, len(out) > 0 && strings.HasPrefix(out[0], "/")
}

func fill(arg string, values map[string]string) (string, bool) {
	ok := true
	out := placeholder.ReplaceAllStringFunc(arg, func(m string) string {
		v, found := values[m[1:len(m)-1]]
		if !found {
			ok = false
		}
		return v
	})
	return out, ok
}

func (r Resolver) env() map[string]string {
	env := map[string]string{}
	for _, name := range r.Cfg.EnvPass {
		if v := r.Getenv(name); v != "" && !strings.ContainsRune(v, 0) {
			env[name] = v
		}
	}
	return env
}
