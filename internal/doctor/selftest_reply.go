package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/hook"
)

// reply is what a hook answered, as far as it answered in the protocol.
type reply struct {
	// text is what the hook printed, trimmed.
	text string
	// decision is the permissionDecision, empty if there is none.
	decision string
}

// run starts the hook with one synthetic event and reads the answer. The
// problem is empty when the hook behaved like a hook: it started, answered in
// time, exited with 0, stayed within the size cap and printed nothing or one
// JSON response for the right event.
func (h *hostChecks) run(ctx context.Context, base Command, p Probe, dir string) (reply, string) {
	input, err := h.probeInput(p, dir)
	if err != nil {
		return reply{}, h.text("selftest.obs.start", "error", err.Error())
	}
	cmd := base
	cmd.Stdin = input
	ctx, cancel := context.WithTimeout(ctx, h.cfg.Selftest.Timeout)
	defer cancel()
	res, err := h.env.Hook.RunCommand(ctx, cmd)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return reply{}, h.text("selftest.obs.timeout", "timeout", h.cfg.Selftest.Timeout.String())
	case err != nil:
		return reply{}, h.text("selftest.obs.start", "error", clean(err.Error()))
	case res.Truncated:
		return reply{}, h.text("selftest.obs.too_large", "max", strconv.Itoa(h.cfg.Selftest.MaxOutput))
	case res.ExitCode != 0:
		return reply{}, h.text("selftest.obs.exit", "code", strconv.Itoa(res.ExitCode), "stderr", h.stderrNote(res.Stderr))
	}
	return h.parseReply(res.Stdout)
}

func (h *hostChecks) stderrNote(stderr []byte) string {
	if text := h.quote(string(stderr)); text != "" {
		return h.text("selftest.obs.stderr", "text", text)
	}
	return ""
}

// quote shortens text from the hook for a message and keeps it on one line.
func (h *hostChecks) quote(s string) string {
	s = clean(s)
	if n := h.cfg.Selftest.QuoteRunes; utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n]) + "..."
	}
	return s
}

// parseReply reads the standard output of a hook that exited with 0.
func (h *hostChecks) parseReply(stdout []byte) (reply, string) {
	text := strings.TrimSpace(string(stdout))
	if text == "" {
		return reply{}, ""
	}
	var resp hook.Response
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		return reply{text: text}, h.text("selftest.obs.not_json", "text", h.quote(text))
	}
	out := resp.HookSpecificOutput
	if out == nil {
		return reply{text: text}, h.text("selftest.obs.no_decision_object", "text", h.quote(text))
	}
	if out.HookEventName != h.st.EventFor("pre") {
		return reply{text: text}, h.text("selftest.obs.wrong_event", "event", h.quote(out.HookEventName))
	}
	return reply{text: text, decision: out.PermissionDecision}, ""
}

// judgeBenign accepts only silence: Zaslon is a guard, no decision leaves the
// user's own permission flow in charge.
func (h *hostChecks) judgeBenign(r reply) (problem, decision string) {
	switch {
	case r.decision != "":
		return h.text("selftest.obs.benign_decision", "decision", h.quote(r.decision)), ""
	case r.text != "":
		return h.text("selftest.obs.benign_text", "text", h.quote(r.text)), ""
	}
	return "", ""
}

// judgeDangerous accepts only a guarded decision.
func (h *hostChecks) judgeDangerous(r reply) (problem, decision string) {
	switch {
	case r.decision == "" && r.text == "":
		return h.text("selftest.obs.allowed"), ""
	case !slices.Contains(h.cfg.Selftest.GuardedDecision, r.decision):
		return h.text("selftest.obs.allow", "decision", h.quote(r.decision)), ""
	}
	return "", r.decision
}
