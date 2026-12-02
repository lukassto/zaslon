package doctor

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

func (h *hostChecks) registered(event string) Result {
	h.load()
	if regs := h.an.ActiveFor(event); len(regs) > 0 {
		return Result{Status: OK, Detail: h.text("registered.ok.detail", "scopes", scopes(regs))}
	}
	var inactive []settings.Registration
	for _, r := range h.an.Inactive {
		if r.Event == event {
			inactive = append(inactive, r)
		}
	}
	if len(inactive) > 0 {
		return Result{
			Status: Fail, Detail: h.text("registered.switched_off.detail", "scopes", scopes(inactive)),
			Fix: h.text("registered.switched_off.fix"),
		}
	}
	return Result{Status: Fail, Detail: h.text("registered.none.detail"), Fix: h.text("registered.none.fix", "hint", h.hint())}
}

// registeredObserver checks an observer event. Without it Zaslon still
// guards every tool call, so a missing hook is a warning, not a failure.
func (h *hostChecks) registeredObserver(event string) Result {
	h.load()
	if regs := h.an.ActiveFor(event); len(regs) > 0 {
		return Result{Status: OK, Detail: h.text("registered.ok.detail", "scopes", scopes(regs))}
	}
	for _, r := range h.an.Inactive {
		if r.Event == event {
			return Result{Status: Warn, Detail: h.text("prompt.switched_off.detail", "scopes", scopes([]settings.Registration{r})), Fix: h.text("registered.switched_off.fix")}
		}
	}
	return Result{Status: Warn, Detail: h.text("prompt.none.detail"), Fix: h.text("prompt.none.fix", "hint", h.hint())}
}

// guarded returns the active registrations of events that guard tool calls.
// Observer events have no matcher and no onFailure, so the checks of those
// two settings skip them.
func (h *hostChecks) guarded() []settings.Registration {
	var out []settings.Registration
	for _, r := range h.an.Active {
		if !h.st.IsObserver(r.Event) {
			out = append(out, r)
		}
	}
	return out
}

func (h *hostChecks) onFailure() Result {
	h.load()
	active := h.guarded()
	var bad []settings.Registration
	for _, r := range active {
		if r.OnFailure != h.st.Hook.OnFailureBlock {
			bad = append(bad, r)
		}
	}
	switch {
	case len(active) == 0:
		return h.noHook()
	case len(bad) > 0:
		return Result{
			Status: Warn,
			Detail: h.text("onfailure.warn.detail", "bad", strconv.Itoa(len(bad)), "total", strconv.Itoa(len(active)), "scopes", scopes(bad)),
			Fix:    h.text("onfailure.warn.fix", "hint", h.hint(), "version", h.st.MinOnFailureVersion()),
		}
	}
	return Result{Status: OK, Detail: h.text("onfailure.ok.detail")}
}

// matcherCovers reports whether the host would run a hook with this matcher
// for the tool. A matcher made only of names is a list, anything else is a
// regular expression.
func (h *hostChecks) matcherCovers(matcher, tool string) (bool, error) {
	m := strings.TrimSpace(matcher)
	if m == "" || m == "*" {
		return true, nil
	}
	if h.cfg.exactRe.MatchString(m) {
		for _, name := range strings.FieldsFunc(m, func(r rune) bool { return strings.ContainsRune(h.cfg.Host.MatcherNameSeparators, r) }) {
			if strings.TrimSpace(name) == tool {
				return true, nil
			}
		}
		return false, nil
	}
	re, err := regexp.Compile(m)
	if err != nil {
		return false, err //nolint:wrapcheck // the caller only needs to know that it failed
	}
	return re.MatchString(tool), nil
}

// matcherGaps lists the tools one registration does not cover.
func (h *hostChecks) matcherGaps(r settings.Registration) []string {
	var gaps []string
	for _, tool := range h.tools() {
		ok, err := h.matcherCovers(r.Matcher, tool)
		if err != nil {
			return append(gaps, h.text("matcher.unusable", "event", r.Event, "scope", string(r.Scope)))
		}
		if !ok {
			gaps = append(gaps, h.text("matcher.misses", "event", r.Event, "scope", string(r.Scope), "tool", tool))
		}
	}
	return gaps
}

func (h *hostChecks) matcher() Result {
	h.load()
	active := h.guarded()
	if len(active) == 0 {
		return h.noHook()
	}
	var gaps []string
	for _, r := range active {
		gaps = append(gaps, h.matcherGaps(r)...)
	}
	if len(gaps) > 0 {
		return Result{
			Status: Warn, Detail: h.text("matcher.warn.detail", "gaps", strings.Join(gaps, "; ")),
			Fix: h.text("matcher.warn.fix", "hint", h.hint()),
		}
	}
	return Result{Status: OK, Detail: h.text("matcher.ok.detail")}
}
