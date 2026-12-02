package doctor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

// finding is one problem of the host posture with the fix for it.
type finding struct{ detail, fix string }

// sandbox reports the protections of the host itself that a text hook cannot
// see: the OS sandbox, the permission mode, allow rules that make a prompt
// irrelevant and the switches that skip an approval. It warns only where
// there is a concrete fix. A host without a sandbox is the default, so that
// alone is information.
func (h *hostChecks) sandbox() Result {
	h.load()
	p := h.posture
	var found []finding
	found = append(found, h.modeFindings(p)...)
	found = append(found, h.ruleFindings(p)...)
	if p.Sandbox.Enabled.Value {
		found = append(found, h.sandboxFindings(p.Sandbox)...)
	}
	summary := h.sandboxSummary(p)
	if len(found) == 0 {
		r := Result{Status: OK, Detail: summary}
		if !p.Sandbox.Enabled.Value {
			r.Fix = h.text("sandbox.off.fix")
		}
		return r
	}
	var details, fixes []string
	for _, f := range found {
		details = append(details, f.detail)
		fixes = append(fixes, f.fix)
	}
	return Result{Status: Warn, Detail: summary + " " + strings.Join(details, " "), Fix: strings.Join(fixes, " ")}
}

func (h *hostChecks) sandboxSummary(p settings.Posture) string {
	mode := "default"
	if p.DefaultMode.Set {
		mode = p.DefaultMode.Value
	}
	if !p.Sandbox.Enabled.Value {
		return h.text("sandbox.summary.off", "mode", mode)
	}
	s := p.Sandbox
	return h.text("sandbox.summary.on", "scope", string(s.Enabled.Scope), "mode", mode,
		"writes", count(s.AllowWrite), "reads", count(s.DenyRead), "domains", count(s.AllowedDomains))
}

// count renders a list length for the summary, the entries themselves are in
// the settings files.
func count(list []string) string { return strconv.Itoa(len(list)) }

func (h *hostChecks) modeFindings(p settings.Posture) []finding {
	var out []finding
	if p.DefaultMode.Set && h.st.IsBypassMode(p.DefaultMode.Value) {
		out = append(out, finding{
			h.text("sandbox.bypass.detail", "mode", p.DefaultMode.Value, "scope", string(p.DefaultMode.Scope)),
			h.text("sandbox.bypass.fix"),
		})
	}
	if p.SkipDangerousPrompt.Value {
		out = append(out, finding{
			h.text("sandbox.skip_prompt.detail", "scope", string(p.SkipDangerousPrompt.Scope)),
			h.text("sandbox.skip_prompt.fix"),
		})
	}
	return out
}

func (h *hostChecks) ruleFindings(p settings.Posture) []finding {
	var out []finding
	if len(p.WideAllow) > 0 {
		rules := make([]string, 0, len(p.WideAllow))
		for _, w := range p.WideAllow {
			rules = append(rules, w.Rule+" ("+string(w.Scope)+")")
		}
		out = append(out, finding{h.text("sandbox.wide.detail", "rules", strings.Join(rules, ", ")), h.text("sandbox.wide.fix")})
	}
	if p.EnableAllProjectMcp.Value {
		out = append(out, finding{
			h.text("sandbox.mcp.detail", "scope", string(p.EnableAllProjectMcp.Scope)),
			h.text("sandbox.mcp.fix"),
		})
	}
	return out
}

// sandboxFindings looks at a sandbox that is switched on: its escape hatches
// and the prerequisites it needs on this system.
func (h *hostChecks) sandboxFindings(s settings.Sandbox) []finding {
	var out []finding
	add := func(detail, fix string, kv ...string) { out = append(out, finding{h.text(detail, kv...), h.text(fix)}) }
	if s.UnsandboxedAllowed() {
		add("sandbox.unsandboxed.detail", "sandbox.unsandboxed.fix")
	}
	if !s.FailIfUnavailable.Value {
		add("sandbox.fail_open.detail", "sandbox.fail_open.fix")
	}
	if s.FilesystemOff.Value {
		add("sandbox.fs_off.detail", "sandbox.fs_off.fix")
	}
	if len(s.ExcludedCommands) > 0 {
		add("sandbox.excluded.detail", "sandbox.excluded.fix", "commands", strings.Join(s.ExcludedCommands, ", "))
	}
	if slices.Contains(h.cfg.Sandbox.Unsupported, h.env.GOOS) {
		add("sandbox.unsupported.detail", "sandbox.unsupported.fix", "os", h.env.GOOS)
	}
	if missing := h.missingPrerequisites(); len(missing) > 0 {
		add("sandbox.missing.detail", "sandbox.missing.fix", "programs", strings.Join(missing, ", "))
	}
	return out
}

// missingPrerequisites names the programs of the sandbox that are not on the
// PATH. It only looks them up and never runs one.
func (h *hostChecks) missingPrerequisites() []string {
	if h.env.LookPath == nil {
		return nil
	}
	var missing []string
	for _, prog := range h.cfg.Sandbox.Prerequisites[h.env.GOOS] {
		if _, err := h.env.LookPath(prog); err != nil {
			missing = append(missing, prog)
		}
	}
	return missing
}
