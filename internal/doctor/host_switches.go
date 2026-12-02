package doctor

import (
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

// switches reports the settings that turn hooks off: disableAllHooks in any
// scope and allowManagedHooksOnly in managed settings. Findings say which
// file and, for disableAllHooks, which managed hooks still run.
func (h *hostChecks) switches() Result {
	h.load()
	var warn, fail []string
	for _, f := range h.an.Findings {
		msg := h.text("switches.finding", "scope", string(f.Scope), "path", f.Path, "message", f.Message)
		if f.Path == "" {
			msg = f.Message
		}
		switch f.Severity {
		case settings.SevFail:
			fail = append(fail, msg)
		case settings.SevWarn:
			warn = append(warn, msg)
		case settings.SevInfo:
			// Information is for the report of the analysis, not a problem.
		}
	}
	note := ""
	if h.an.ManagedOpaque {
		note = h.text("switches.opaque_note")
	}
	switch {
	case len(fail) > 0:
		return Result{
			Status: Fail, Detail: h.text("switches.fail.detail", "problems", strings.Join(append(fail, warn...), "; "), "note", note),
			Fix: h.text("switches.fail.fix"),
		}
	case len(warn) > 0:
		return Result{
			Status: Warn, Detail: h.text("switches.warn.detail", "problems", strings.Join(warn, "; "), "note", note),
			Fix: h.text("switches.warn.fix"),
		}
	}
	return Result{Status: OK, Detail: h.text("switches.ok.detail", "note", note)}
}

// writable reports which settings files the agent could edit. It is
// information, not a verdict: whether that is acceptable depends on the
// setup (the user scope is protected by a deny rule, managed settings by the
// system directory permissions).
func (h *hostChecks) writable() Result {
	h.load()
	if !h.st.HasModeBits(h.env.GOOS) {
		return Result{Status: OK, Detail: h.text("writable.modeless.detail")}
	}
	var open, closed []string
	for _, s := range h.sources {
		if !s.Exists() {
			continue
		}
		info, err := h.env.FS.Stat(s.Path)
		if err != nil {
			continue
		}
		label := string(s.Scope) + " " + s.Path
		if uint32(info.Mode().Perm())&uint32(h.cfg.Host.ModeOwnerWrite) != 0 {
			open = append(open, label)
		} else {
			closed = append(closed, label)
		}
	}
	if len(open) == 0 {
		return Result{Status: OK, Detail: h.text("writable.none.detail")}
	}
	d := h.text("writable.open", "open", strings.Join(open, ", "))
	if len(closed) > 0 {
		d += h.text("writable.closed", "closed", strings.Join(closed, ", "))
	}
	return Result{Status: OK, Detail: d + h.text("writable.info"), Fix: h.text("writable.fix")}
}
