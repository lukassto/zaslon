package doctor

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

// selftest runs the PreToolUse hook the host would run, for real, with two
// synthetic events: a harmless call, which must get no decision, and a call
// that reads credentials, which must get ask or deny. It proves that the
// registered command starts, is Zaslon, speaks the protocol and guards.
//
// The hook runs in a temporary directory that is also its home, config,
// state and project directory, with an environment built from scratch. The
// credential path in the event is below that home, so no real file is named,
// and audit entries and taint state go to the temporary state directory, not
// to the user's.
func (h *hostChecks) selftest(ctx context.Context) Result {
	h.load()
	regs := distinctBinaries(h.an.ActiveFor(h.event("pre")))
	if len(regs) == 0 {
		return h.noHook()
	}
	if h.env.TempDir == nil {
		return Result{Status: Warn, Detail: h.text("selftest.unavailable.detail"), Fix: h.text("selftest.unavailable.fix")}
	}
	dir, cleanup, err := h.env.TempDir(h.cfg.Selftest.TempPattern)
	if err != nil {
		return Result{Status: Warn, Detail: h.text("selftest.no_temp.detail", "error", clean(err.Error())), Fix: h.text("selftest.no_temp.fix")}
	}
	if cleanup != nil {
		defer cleanup()
	}
	var problems []string
	decision := ""
	for _, r := range regs {
		probs, dec := h.probeHook(ctx, r, dir)
		problems = append(problems, probs...)
		if decision == "" {
			decision = dec
		}
	}
	if len(problems) > 0 {
		argv := h.st.Argv(regs[0].Binary, regs[0].Arg)
		return Result{
			Status: Fail, Detail: h.text("selftest.fail.detail", "problems", strings.Join(problems, "; ")),
			Fix: h.text("selftest.fail.fix", "hint", h.hint(), "command", strings.Join(argv, " ")),
		}
	}
	return Result{Status: OK, Detail: h.text("selftest.ok.detail", "binary", joinBinaries(regs), "decision", decision)}
}

// distinctBinaries keeps one registration per binary: two scopes that point
// at the same file would only run the same test twice.
func distinctBinaries(regs []settings.Registration) []settings.Registration {
	var out []settings.Registration
	for _, r := range regs {
		if !slices.ContainsFunc(out, func(o settings.Registration) bool { return o.Binary == r.Binary }) {
			out = append(out, r)
		}
	}
	return out
}

func joinBinaries(regs []settings.Registration) string {
	names := make([]string, len(regs))
	for i, r := range regs {
		names[i] = r.Binary
	}
	return strings.Join(names, ", ")
}

// probeHook runs both events against one registration. It returns the
// problems found and the decision the credential read got.
func (h *hostChecks) probeHook(ctx context.Context, r settings.Registration, dir string) (problems []string, decision string) {
	s := h.cfg.Selftest
	base := Command{Argv: h.st.Argv(r.Binary, r.Arg), Dir: dir, Env: h.childEnv(dir), MaxOutput: s.MaxOutput}
	for _, p := range []struct {
		id    string
		probe Probe
		judge func(reply) (string, string)
	}{
		{"selftest.call.benign", s.Benign, h.judgeBenign},
		{"selftest.call.dangerous", s.Dangerous, h.judgeDangerous},
	} {
		rep, problem := h.run(ctx, base, p.probe, dir)
		if problem == "" {
			problem, decision = p.judge(rep)
		}
		if problem != "" {
			problems = append(problems, h.text("selftest.problem", "binary", r.Binary, "what", h.text(p.id), "problem", problem))
		}
	}
	return problems, decision
}

// probeInput builds the synthetic PreToolUse input for a probe.
func (h *hostChecks) probeInput(p Probe, dir string) ([]byte, error) {
	s := h.cfg.Selftest
	doc := map[string]any{
		"hook_event_name": h.event("pre"),
		"session_id":      s.SessionID,
		"cwd":             dir,
		"permission_mode": s.PermissionMode,
		"tool_name":       p.Tool,
		"tool_input":      map[string]any{"command": strings.Join(p.CommandParts, "")},
		"tool_use_id":     s.ToolUseID,
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, err //nolint:wrapcheck // a map of strings always encodes, the caller treats it as a bug
	}
	return data, nil
}

// childEnv is the complete environment of the hook process. Home, config,
// cache and temporary directories, the state directory and the audit file
// all lie in dir, and only the variables named in the configuration are
// passed on from the real environment.
func (h *hostChecks) childEnv(dir string) []string {
	s := h.cfg.Selftest
	state := filepath.Join(dir, s.StateSubdir)
	env := make([]string, 0, len(s.HomeEnv)+len(s.PassthroughEnv)+4)
	for _, k := range s.HomeEnv {
		env = append(env, k+"="+dir)
	}
	env = append(env,
		s.StateEnv+"="+state,
		s.AuditEnv+"="+filepath.Join(state, s.AuditFile),
		s.ProjectEnv+"="+dir,
		s.ConfigEnv+"="+filepath.Join(dir, ".claude"),
	)
	if h.env.Getenv != nil {
		for _, k := range s.PassthroughEnv {
			if v := h.env.Getenv(k); v != "" {
				env = append(env, k+"="+v)
			}
		}
	}
	return env
}
