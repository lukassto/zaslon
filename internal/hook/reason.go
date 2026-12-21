package hook

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/secrets"
)

// Verdicts a Decision can carry.
const (
	VerdictAllow = "allow"
	VerdictAsk   = "ask"
	VerdictDeny  = "deny"
)

// UpdatedInput is the replacement tool input of a [Decision]. It is a struct
// behind a pointer so that a Decision stays comparable.
type UpdatedInput struct{ Fields map[string]any }

// Decision is the answer of the policy engine for one PreToolUse call.
type Decision struct {
	// Verdict is "allow", "ask" or "deny". Any other value is an evaluator
	// error and ends in ask.
	Verdict string
	// RuleID is the stable id of the rule that decided, such as
	// "db.sql.drop-table".
	RuleID string
	// Reason says why, in one sentence and without the secret it is about.
	Reason string
	// Intent is the parsed intent of the call, shown to the human on ask.
	Intent string
	// Alternative is what the agent may do instead, empty if there is none.
	Alternative string
	// Message is the one-line cause written by the rule author. It replaces
	// Reason in the text for the agent when set.
	Message string
	// FixSuggestion is a concrete safer step. It replaces Alternative in the
	// text for the agent when set.
	FixSuggestion string
	// Blast is the measured line of numbers for an ask or deny, such as
	// "would delete 214 files". It is empty when the rule has no measurement or
	// the measurement failed. It is shown on a line of its own after the cause.
	Blast string
	// Lift is the line that tells the owner how to lift the taint that held
	// the call back, with the command to run in their own terminal. It is
	// empty when the taint is not the cause. The text is shown on a line of
	// its own at the end, after the fix.
	Lift string
	// NoOpinion makes the hook answer with nothing at all, whatever
	// Options.EmitAllow says. A verdict that was observed only must leave the
	// decision to the host: an explicit allow would skip the host's own
	// permission prompt, which the user still wants.
	NoOpinion bool
	// UpdatedInput replaces the whole tool input when the host runs the call.
	// The hook then answers with updatedInput and always writes it, whatever
	// Options.EmitAllow says. Verdict may be empty: the host's own permission
	// flow decides, but on the new input.
	UpdatedInput *UpdatedInput
	// Notice is shown to the human next to an UpdatedInput.
	Notice string
	// Trigger names what caused the verdict, nil when nothing is known. It
	// holds the text of a part of the agent's own command, which
	// [Config.FormatAsk] redacts, and never any text of an untrusted value.
	Trigger *Trigger
}

// Limits for text that ends up in a message. They keep a prompt readable and
// stop a long input from pushing the rule id and the real intent out of view.
const (
	maxRuleIDRunes  = 80
	maxReasonRunes  = 300
	maxIntentRunes  = 300
	maxClaimedRunes = 200
	maxAltRunes     = 300
	maxNoticeRunes  = 600
	maxBlastRunes   = 200
	maxLiftRunes    = 300
	// maxAgentTypeRunes keeps an agent type to a name.
	maxAgentTypeRunes = 60
)

// FormatReason renders the message for a Decision with the embedded default
// limits. See [Config.FormatReason].
func FormatReason(d Decision, claimed string) string {
	c := MustDefaults()
	return c.FormatReason(d, claimed)
}

// AskContext is what the text of an ask knows about the call besides the
// decision. Everything in it came from the host or the agent, so the text
// sanitises it.
type AskContext struct {
	// Claimed is the reason the agent gave for its call.
	Claimed string
	// Shell says the call is a shell command, and Command is its text. An ask
	// for such a call shows the command and says when no reason was given.
	Shell   bool
	Command string
	// Subagent says that a subagent made the call and AgentType is the type the
	// host named, which may be empty.
	Subagent  bool
	AgentType string
	// View says how the command is shown: ViewSummary, ViewFull or ViewOff.
	// The zero value is ViewFull. Summary is the text for ViewSummary, built
	// by [Config.WithView] from the redacted command.
	View    string
	Summary string
}

// The ways an ask shows the command, see hook.command_view.
const (
	// ViewSummary shows a short line of what the command does, on a line of its
	// own.
	ViewSummary = "summary"
	// ViewFull repeats the whole command after "Command:".
	ViewFull = "full"
	// ViewOff leaves the command out.
	ViewOff = "off"
)

// CommandSummarizer turns a redacted command into a short line for a person.
type CommandSummarizer interface {
	Summarize(command string, limit int) string
}

// neutralSummary is shown when the summarizer fails, so that a bug in it never
// hides that there is a command and never changes the verdict.
const neutralSummary = "a command Zaslon cannot read"

// WithView prepares ac for the view of the options. The summary is built from
// the redacted command, so it holds the same labels the full view would. A
// view of "summary" without a summarizer falls back to the full command, which
// shows more and never less.
func (c *Config) WithView(ac AskContext, opts Options) AskContext {
	ac.View = opts.CommandView
	switch ac.View {
	case ViewOff, ViewFull:
	case ViewSummary:
		if opts.Summarizer == nil {
			ac.View = ViewFull
			break
		}
		ac.Summary = summarize(opts.Summarizer, redacted(ac.Command), opts.SummaryMax)
	default:
		ac.View = ViewFull
	}
	return ac
}

func summarize(s CommandSummarizer, command string, limit int) (out string) {
	defer func() {
		if recover() != nil {
			out = neutralSummary
		}
	}()
	return s.Summarize(command, limit)
}

// AskContextOf reads the agent of an input and the claim of its command.
func AskContextOf(in Input) AskContext {
	cmd, shell := in.ToolInput["command"].(string)
	return AskContext{Claimed: ClaimedReason(in), Shell: shell, Command: cmd, Subagent: in.AgentID != "", AgentType: in.AgentType}
}

// FormatReason renders the message for a Decision in the format of
// docs/agents/denials.md. The claimed argument is the reason the agent gave
// for its call. It is shown only on ask, labelled as unverified, and never
// influences the verdict. Allow has no message and yields the empty string.
//
// Every field is passed through Sanitize because Intent and the agent's claim
// echo text that the agent wrote. The whole text is held to the configured
// denial.max_runes: the fix line is shortened first, so the rule id and the
// cause always stay whole.
func (c *Config) FormatReason(d Decision, claimed string) string {
	return c.FormatAsk(d, AskContext{Claimed: claimed})
}

// FormatAsk is [Config.FormatReason] with what is known about the call. An ask
// of a subagent names the agent type in its first line, so the human who sees
// it knows which agent wants the call.
func (c *Config) FormatAsk(d Decision, ac AskContext) string {
	id := sanitizeRuleID(d.RuleID)
	cause := d.Message
	if cause == "" {
		cause = d.Reason
	}
	reason := sentence(Sanitize(cause, maxReasonRunes))
	fix, label := d.FixSuggestion, c.Text("denial.label_fix")
	if fix == "" {
		fix, label = d.Alternative, c.Text("denial.label_alternative")
	}
	fix = Sanitize(fix, maxAltRunes)

	head := c.formatHead(d, id, reason, ac)
	if blast := Sanitize(d.Blast, maxBlastRunes); blast != "" && head != "" {
		head += "\n" + c.Text("denial.label_blast") + blast
	}
	lift := ""
	if l := Sanitize(d.Lift, maxLiftRunes); l != "" {
		lift = "\n" + l
	}
	switch {
	case head == "":
		return ""
	case fix != "":
		return head + "\n" + label + c.fitFix(head+lift, label, fix) + lift
	case d.Verdict == VerdictDeny:
		return head + "\n" + c.Text("denial.no_fix") + lift
	}
	return head + lift
}

// formatHead renders the lines before the fix: outcome, rule id and cause,
// and for an ask the intent and the unverified claim. It is empty for a
// verdict that has no message.
func (c *Config) formatHead(d Decision, id, reason string, ac AskContext) string {
	var head strings.Builder
	switch d.Verdict {
	case VerdictDeny:
		head.WriteString("zaslon: denied [" + id + "]")
	case VerdictAsk:
		head.WriteString("zaslon: ask [" + id + "]")
		if ac.Subagent {
			head.WriteString(" " + c.subagentLabel(ac.AgentType))
		}
	default:
		return ""
	}
	if reason != "" {
		head.WriteString(" " + reason)
	}
	for _, line := range c.triggerLines(d, id) {
		head.WriteString("\n" + line)
	}
	if d.Verdict == VerdictDeny && ac.Shell {
		// One fact in one place: a denied command is no hint to make the same
		// change with an editor tool, whatever rule denied it.
		head.WriteString("\n" + c.Text("denial.other_tool"))
	}
	if d.Verdict == VerdictAsk {
		if intent := Sanitize(d.Intent, maxIntentRunes); intent != "" {
			head.WriteString("\nIntent: " + intent)
		}
		switch cl := Sanitize(strings.ReplaceAll(redacted(ac.Claimed), `"`, "'"), maxClaimedRunes); {
		case cl != "":
			head.WriteString("\nReason \"" + cl + "\" (claimed by the agent, unverified)")
		case ac.Shell:
			head.WriteString("\n" + c.Text("denial.no_reason"))
		}
		if ac.Shell && !slices.Contains(c.Denial.NoCommandRules, id) {
			head.WriteString(c.commandLine(ac))
		}
	}
	return head.String()
}

// commandLine is the line (with its line break) that shows the command, or ""
// when the view leaves it out. The summary has no label: it is a line of its
// own. The limit here is only a bound, the summarizer keeps its own length and
// never gets a danger step cut by it.
func (c *Config) commandLine(ac AskContext) string {
	switch ac.View {
	case ViewOff:
		return ""
	case ViewSummary:
		if sum := Sanitize(ac.Summary, c.Denial.MaxCommandRunes); sum != "" {
			return "\n" + sum
		}
		return ""
	}
	if cmd := Sanitize(redacted(ac.Command), c.Denial.MaxCommandRunes); cmd != "" {
		return "\n" + c.Text("denial.label_command") + cmd
	}
	return ""
}

// redacted removes the secrets from a text the agent wrote before the ask shows
// it. The ask goes to the host's permission prompt and its transcript, so a
// literal secret in the command (the very thing the secret rules ask about)
// would be repeated there. The text keeps its shape: only the secret is
// replaced by a label, and a text that cannot be scanned is replaced whole.
func redacted(text string) string {
	out, _ := secrets.Redact(text)
	return out
}

// subagentLabel names the subagent in the first line of an ask.
func (c *Config) subagentLabel(agentType string) string {
	if t := Sanitize(agentType, maxAgentTypeRunes); t != "" {
		return c.Text("denial.subagent", "type", t)
	}
	return c.Text("denial.subagent_untyped")
}

// fitFix shortens the fix text so that head, label and fix together stay
// within the configured limit, but never below the configured minimum.
func (c *Config) fitFix(head, label, fix string) string {
	room := c.Denial.MaxRunes - utf8.RuneCountInString(head) - utf8.RuneCountInString(label) - 1
	room = max(room, c.Denial.MinFixRunes)
	return sentence(Sanitize(fix, room))
}

// sentence appends a full stop unless the text already ends in punctuation.
func sentence(s string) string {
	if s == "" {
		return s
	}
	switch s[len(s)-1] {
	case '.', '!', '?':
		return s
	}
	return s + "."
}

// sanitizeRuleID keeps rule ids to a safe alphabet. A rule id is trusted
// policy data, but one that is missing or odd must not break the message
// format that agents are told to recognise.
func sanitizeRuleID(id string) string {
	var b strings.Builder
	n := 0
	for _, r := range id {
		if n == maxRuleIDRunes {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
		n++
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// Sanitize makes text that came from the agent safe to show to a human and
// to echo back to the agent. It removes control characters, line breaks,
// bidirectional controls, zero-width and other invisible format characters,
// private use, surrogate and unassigned code points and variation selectors, turns every
// kind of space into a plain space, replaces invalid UTF-8 with U+FFFD,
// collapses runs of spaces and cuts the result to maxRunes runes (maxRunes <= 0
// means no cut). A text that was cut ends in "...".
//
// The point is that what the human reads is what is there: no hidden
// instruction, no second line that looks like part of the Zaslon message and
// no reordered text.
func Sanitize(s string, maxRunes int) string {
	var b strings.Builder
	runes := 0
	space := true // true at the start so leading spaces are dropped
	cut := false
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		s = s[size:]
		if r == utf8.RuneError && size == 1 {
			r = '\ufffd'
		}
		r, keep := normalize(r)
		if !keep || (r == ' ' && space) {
			continue
		}
		if maxRunes > 0 && runes >= maxRunes {
			cut = true
			break
		}
		space = r == ' '
		b.WriteRune(r)
		runes++
	}
	out := strings.TrimRight(b.String(), " ")
	if cut {
		out += "..."
	}
	return out
}

// normalize maps a rune to what may be shown: every kind of space becomes a
// plain space, and invisible or unassigned characters are dropped (keep is
// false). The replacement character stays: it is visible and honest about
// broken input.
func normalize(r rune) (out rune, keep bool) {
	switch {
	case r == '\ufffd':
		return r, true
	case unicode.IsSpace(r) || unicode.Is(unicode.Zs, r) || r == '\u2028' || r == '\u2029' || r == '\u0085':
		return ' ', true
	case !unicode.IsPrint(r), isVariationSelector(r), isFiller(r):
		// IsPrint drops controls, format characters (bidi, zero width,
		// tags), private use, surrogates and unassigned code points.
		return r, false
	}
	return r, true
}

// isFiller reports characters that render as nothing but are letters or
// marks, so IsPrint keeps them: the combining grapheme joiner and the Hangul
// and halfwidth Hangul fillers.
func isFiller(r rune) bool {
	switch r {
	case '\u034F', '\u115F', '\u1160', '\u3164', '\uFFA0':
		return true
	}
	return false
}

// isVariationSelector reports U+FE00 to U+FE0F and U+E0100 to U+E01EF. They
// are nonspacing marks, so the Cf test does not catch them, and they can
// carry hidden data after a visible character.
func isVariationSelector(r rune) bool {
	return (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF)
}

// ClaimedReason extracts the agent's claim from a Bash command: the text
// after the last "# reason:" comment marker. It returns the empty string for
// other tools and for commands without a claim. It does not parse shell, so a
// marker inside quotes also counts. That is harmless: the claim is only
// displayed, labelled as unverified, and never changes a verdict.
func ClaimedReason(in Input) string {
	cmd, ok := in.ToolInput["command"].(string)
	if !ok {
		return ""
	}
	const marker = "# reason:"
	i := strings.LastIndex(cmd, marker)
	if i < 0 {
		return ""
	}
	rest := cmd[i+len(marker):]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	return strings.TrimSpace(rest)
}
