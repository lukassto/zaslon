package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/version"
)

// The machine-readable side of `zaslon learn`, for an approval client: a
// window that shows a person "you allowed this N times, remember it?" and
// accepts with one click.
//
// What this channel trusts, and what it does not:
//   - The agent cannot run `learn --apply`, `--dismiss` or `--undismiss`: the
//     selfprotect pack denies them, and refuseAgent looks at the agent markers.
//     That is the same protection as for `zaslon allow`, and as weak where
//     those are weak, see the threat model.
//   - `--ui-confirmed` cannot prove that a person clicked. It states that the
//     caller did the asking. A process that runs outside the agent's tool calls
//     with the rights of the person can pass it. The flag is therefore refused
//     when stdin is a pipe or a file (a hook is fed through one), when the
//     parent is a zaslon hook, in an agent session, and when a possession
//     factor is on, because a client cannot type a factor for the person.
//   - The index is a cache for display. An apply never reads it: it reads the
//     audit log again and checks the evidence itself.

// failJSON prints an error and returns the failure code. In JSON mode the
// error is a document on stdout, otherwise a line on stderr.
func (c learnCmd) failJSON(o learnOpts, code string, err error) int {
	if o.json() {
		return c.jsonOut(learn.ErrorOut{Schema: learn.Schema, Error: learn.ErrorBody{Code: code, Message: c.errText(err)}}, ExitFail)
	}
	return c.fail(err)
}

// failMsg is failJSON for an error that has its own message in the catalogue.
func (c learnCmd) failMsg(o learnOpts, code, key string, kv ...string) int {
	text := strings.TrimSpace(c.Msg.Text(key, kv...))
	if o.json() {
		return c.jsonOut(learn.ErrorOut{Schema: learn.Schema, Error: learn.ErrorBody{Code: code, Message: text}}, ExitFail)
	}
	c.line(c.Err, text)
	return ExitFail
}

// jsonOut writes one document and returns code.
func (s shared) jsonOut(doc any, code int) int {
	enc := json.NewEncoder(s.Out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return ExitFail
	}
	return code
}

// readLogFor is readLog with the failures of a JSON run as documents.
func (c learnCmd) readLogFor(cfg config.Config, o learnOpts) ([]audit.Entry, int) {
	path := o.file
	if path == "" {
		p, err := c.auditPath(cfg)
		if err != nil {
			return nil, c.failJSON(o, learn.CodeInternal, err)
		}
		path = p
	}
	var entries []audit.Entry
	_, err := audit.Scan(path, func(e audit.Entry) { entries = append(entries, e) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil, c.failMsg(o, learn.CodeNoLog, "cli.audit.missing", "path", path)
	}
	if err != nil {
		return nil, c.failJSON(o, learn.CodeInternal, err)
	}
	return entries, ExitOK
}

// learnState opens the file with the dismissals.
func (c learnCmd) learnState(cfg config.Config, lc learn.Config) (learn.State, error) {
	dir, err := c.stateDir(cfg)
	if err != nil {
		return learn.State{}, err
	}
	return learn.State{FS: c.FS, Path: filepath.Join(dir, lc.UI.StateFile)}, nil
}

// visible is the suggestions that no dismissal hides.
func (c learnCmd) visible(cfg config.Config, an analysis) []learn.Suggestion {
	st, err := c.learnState(cfg, an.lc)
	if err != nil {
		return c.classInForce(cfg, slices.Clone(an.result.Suggestions))
	}
	hidden := st.Hidden(c.Now())
	return c.classInForce(cfg, slices.DeleteFunc(slices.Clone(an.result.Suggestions), func(s learn.Suggestion) bool { return hidden[s.ID] }))
}

// docOf renders a suggestion for a client.
func (c learnCmd) docOf(s learn.Suggestion, lc learn.Config, ac approval.Config) learn.SuggestionDoc {
	reason := c.Msg.Text("cli.learn.json_reason", "ran", itoa(s.Ran), "days", itoa(s.Days), "first", day(s.First), "last", day(s.Last), "project", s.Project)
	why := c.Msg.Text("cli.learn.json_why", "count", itoa(lc.MinCount), "days", itoa(lc.MinDistinctDays), "window", itoa(lc.WindowDays))
	return learn.Doc(s, lc, ac, reason, why)
}

func (c learnCmd) docs(list []learn.Suggestion, lc learn.Config, ac approval.Config) []learn.SuggestionDoc {
	out := make([]learn.SuggestionDoc, 0, len(list))
	for _, s := range list {
		out = append(out, c.docOf(s, lc, ac))
	}
	return out
}

// suggestJSON is `--suggest --format json`.
func (c learnCmd) suggestJSON(cfg config.Config, an analysis) int {
	return c.jsonOut(learn.SuggestOut{Schema: learn.Schema, Suggestions: c.docs(c.visible(cfg, an), an.lc, an.ac)}, ExitOK)
}

// listJSON is `--list --format json`: what a review window shows.
func (c learnCmd) listJSON(cfg config.Config, an analysis) int {
	out := learn.ListOut{Schema: learn.Schema, Suggestions: c.docs(c.visible(cfg, an), an.lc, an.ac), Dismissed: []learn.DismissedDoc{}, Approvals: []learn.ApprovalDoc{}}
	if st, err := c.learnState(cfg, an.lc); err == nil {
		list, _ := st.Dismissals()
		for _, d := range list {
			out.Dismissed = append(out.Dismissed, dismissedDoc(d, c.Now()))
		}
	}
	store, err := c.approvalStore(cfg, an.ac)
	if err != nil {
		return c.failJSON(learnOpts{format: formatJSON}, learn.CodeInternal, err)
	}
	list, err := store.List()
	if err != nil {
		return c.failJSON(learnOpts{format: formatJSON}, learn.CodeInternal, err)
	}
	basis := c.rulesBasis(cfg)
	for _, a := range list {
		if a.Kind == approval.KindLearned && a.Active(c.Now()) {
			out.Approvals = append(out.Approvals, approvalDoc(a, basis))
		}
	}
	return c.jsonOut(out, ExitOK)
}

func dismissedDoc(d learn.Dismissal, now time.Time) learn.DismissedDoc {
	return learn.DismissedDoc{ID: d.ID, Rule: d.Rule, Shape: d.Shape, Project: d.Project, At: d.At, Until: d.Until, Active: d.Active(now)}
}

func approvalDoc(a approval.Approval, basis string) learn.ApprovalDoc {
	return learn.ApprovalDoc{
		ID: a.ID, Kind: a.Kind, Rule: a.Scope.Value, Shape: a.Shape, Project: a.Project.Path, Created: a.Created, Expires: a.Expires,
		Suggestion: a.Suggestion, InForce: basis != "" && a.Basis == basis,
	}
}

// rulesBasis names the rules in force: the release of the binary and the
// version of the installed rules bundle. A learned approval counts only while
// both are the ones it was made under, so a changed rule never inherits a yes
// that was given for the old one. Any release changes the basis, which is
// coarser than a per-rule fingerprint and errs on the side of asking again.
func (s shared) rulesBasis(c config.Config) string {
	bundle := "-"
	if b, _ := s.installedRules(c); b != nil {
		bundle = b.Version()
	}
	return version.Version + "|" + bundle
}

// dismissCmd is `--dismiss` and `--undismiss`.
func (c learnCmd) dismissCmd(cfg config.Config, o learnOpts, an analysis) int {
	if c.refuseAgent("learn", cfg) {
		return c.agentRefusal(cfg, o)
	}
	st, err := c.learnState(cfg, an.lc)
	if err != nil {
		return c.failJSON(o, learn.CodeInternal, err)
	}
	if o.undismiss != "" {
		return c.undismiss(st, o)
	}
	s, ok := an.result.FindID(o.dismiss)
	if !ok {
		return c.failMsg(o, learn.CodeUnknown, "cli.learn.err.unknown", "id", o.dismiss)
	}
	d, err := st.Dismiss(s, o.hide, c.Now())
	if err != nil {
		return c.failJSON(o, learn.CodeInternal, err)
	}
	if o.json() {
		return c.jsonOut(learn.DismissOut{Schema: learn.Schema, DismissedOne: dismissedDoc(d, c.Now())}, ExitOK)
	}
	c.printf(c.Out, "cli.learn.dismissed", "id", s.ID, "until", untilText(d.Until))
	return ExitOK
}

func (c learnCmd) undismiss(st learn.State, o learnOpts) int {
	if err := st.Undismiss(o.undismiss); err != nil {
		if errors.Is(err, learn.ErrNotDismissed) {
			return c.failMsg(o, learn.CodeNotDismissed, "cli.learn.err.not_dismissed", "id", o.undismiss)
		}
		return c.failJSON(o, learn.CodeInternal, err)
	}
	if o.json() {
		return c.jsonOut(learn.UndismissOut{Schema: learn.Schema, Undismissed: o.undismiss}, ExitOK)
	}
	c.printf(c.Out, "cli.learn.undismissed", "id", o.undismiss)
	return ExitOK
}

func untilText(until string) string {
	if until == "" {
		return "for good"
	}
	return "until " + until
}

// agentRefusal answers a refusal in an agent session. refuseAgent already
// wrote the text to stderr, so only a JSON document is added.
func (c learnCmd) agentRefusal(cfg config.Config, o learnOpts) int {
	if o.json() {
		name, _ := c.agentVar(cfg)
		return c.failMsg(o, learn.CodeRefusedAgent, "cli.refuse_agent", "command", "learn", "variable", name)
	}
	return ExitFail
}

// applyUI is `--apply ID --ui-confirmed`: the approval of a suggestion without
// a terminal question, for a client that asked a person.
func (c learnCmd) applyUI(cfg config.Config, o learnOpts, an analysis) int {
	if name, ok := c.agentVar(cfg); ok {
		return c.failMsg(o, learn.CodeRefusedAgent, "cli.refuse_agent", "command", "learn", "variable", name)
	}
	if code := c.channelRefusal(o); code != ExitOK {
		return code
	}
	if c.factorActive() {
		return c.failMsg(o, learn.CodeFactorRequired, "cli.learn.err.factor_required")
	}
	if !cfg.Audit.Enabled {
		return c.failMsg(o, learn.CodeAuditOff, "cli.learn.err.audit_off")
	}
	// The evidence is read from the log again, here, and not from the index.
	s, ok := an.result.FindID(o.apply)
	if !ok {
		return c.failMsg(o, learn.CodeNotValid, "cli.learn.err.not_valid", "id", o.apply)
	}
	if !slices.ContainsFunc(c.visible(cfg, an), func(v learn.Suggestion) bool { return v.ID == s.ID }) {
		return c.failMsg(o, learn.CodeDismissed, "cli.learn.err.dismissed", "id", s.ID)
	}
	if n := uiApplies(an.entries, c.Now()); n >= an.lc.UI.MaxAppliesPerDay {
		return c.failMsg(o, learn.CodeRateLimited, "cli.learn.err.rate_limited", "count", itoa(n), "max", itoa(an.lc.UI.MaxAppliesPerDay))
	}
	refusal, grace := c.uiPresence("learn", c.presenceText(s), o.graceFd)
	if refusal.code != "" {
		return c.failMsg(o, refusal.code, refusal.key, refusal.kv...)
	}
	return c.createLearned(cfg, o, an, s, grace)
}

// channelRefusal checks that the process was not started the way a hook is.
func (c learnCmd) channelRefusal(o learnOpts) int {
	if key, kv := c.uiChannelProblem(); key != "" {
		return c.failMsg(o, channelCode(key), key, kv...)
	}
	return ExitOK
}

// channelCode maps the message of a channel refusal to its error code.
func channelCode(key string) string {
	switch key {
	case keyRefusedStdin:
		return learn.CodeRefusedStdin
	case keyRefusedHook:
		return learn.CodeRefusedHook
	}
	return ""
}

// Messages of a refused client channel, shared by every command that has a
// --ui-confirmed form.
const (
	keyRefusedStdin = "cli.learn.err.refused_stdin"
	keyRefusedHook  = "cli.learn.err.refused_hook"
)

// uiChannelProblem checks that the process was not started the way a hook is:
// standard input is a terminal or the null device, and the parent is not a
// zaslon hook. It returns the message key and values of the refusal, or "".
func (s shared) uiChannelProblem() (key string, kv []string) {
	if k := s.Platform.StdinKind; k != "tty" && k != "null" {
		return keyRefusedStdin, []string{"kind", k}
	}
	if s.ParentCommand != nil && isHookCommand(s.ParentCommand()) {
		return keyRefusedHook, nil
	}
	return "", nil
}

// isHookCommand says whether a command line is a zaslon hook process: a word
// whose base name is zaslon followed by the word hook.
func isHookCommand(cmdline string) bool {
	words := strings.Fields(cmdline)
	for i, w := range words {
		if filepath.Base(w) == "zaslon" && i+1 < len(words) && words[i+1] == "hook" {
			return true
		}
	}
	return false
}

// factorActive says whether a possession factor is on or required. A client
// cannot type the code for the person, so it must not skip the factor. A state
// that cannot be read counts as on.
func (s shared) factorActive() bool {
	if s.authRequired() {
		return true
	}
	svc, err := s.authService(context.Background())
	if err != nil {
		return true
	}
	st, err := svc.State()
	return err != nil || st.Enabled
}

// Audit event of an accepted suggestion, and the value of confirmed_by.
const (
	eventLearnApply = "learn_apply"
	confirmedByUI   = "ui"
)

// uiApplies counts the applies of a client in the 24 hours before now. The
// audit log is the counter: it is chained, and the agent cannot write it. An
// entry stamped after now counts too, which only makes the limit stricter.
func uiApplies(entries []audit.Entry, now time.Time) int {
	n := 0
	for _, e := range entries {
		if e.Event != eventLearnApply || e.ConfirmedBy != confirmedByUI {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, e.Time); err == nil && now.Sub(t) < 24*time.Hour {
			n++
		}
	}
	return n
}

// createLearned stores the approval and the audit entry. Without the entry
// there is no approval: the entry is the rate limit and the record.
func (c learnCmd) createLearned(cfg config.Config, o learnOpts, an analysis, s learn.Suggestion, grace *learn.GraceDoc) int {
	if s.Class != "" {
		return c.createClass(cfg, o, s, grace)
	}
	store, err := c.approvalStore(cfg, an.ac)
	if err != nil {
		return c.failJSON(o, learn.CodeInternal, err)
	}
	basis := c.rulesBasis(cfg)
	n := approval.NewApproval{Scope: s.Scope, Shape: s.Shape, Project: approval.Project{Path: s.Project}, TTL: s.Learned}
	ev := approval.Evidence{Runs: s.Ran, Days: s.Days, First: s.First.UTC().Format(time.RFC3339), Last: s.Last.UTC().Format(time.RFC3339)}
	a, err := store.AddLearned(n, approval.Learned{Suggestion: s.ID, Basis: basis, Evidence: ev}, c.Now())
	if err != nil {
		code := learn.CodeInternal
		if strings.Contains(err.Error(), "prune or revoke") {
			code = learn.CodeStoreFull
		}
		return c.failJSON(o, code, err)
	}
	sink := c.openAudit(cfg)
	if sink == nil {
		_ = store.Revoke(a.ID)
		return c.failMsg(o, learn.CodeAuditOff, "cli.learn.err.audit_off")
	}
	entry := audit.Entry{
		Version: 1, Event: eventLearnApply, Tool: "learn", Rule: s.Scope.Value, Shape: s.Shape, Project: s.Project,
		Approval: a.ID, ConfirmedBy: confirmedByUI, Reason: "learned", ZaslonVersion: version.Version,
	}
	if err := sink.Append(entry); err != nil {
		_ = store.Revoke(a.ID)
		return c.failJSON(o, learn.CodeInternal, err)
	}
	return c.jsonOut(learn.ApplyOut{Schema: learn.Schema, Approval: approvalDoc(a, basis), Grace: grace}, ExitOK)
}

// presenceText is what the presence check shows for taking a suggestion.
func (c learnCmd) presenceText(s learn.Suggestion) string {
	if s.Class != "" {
		return c.Msg.Text("cli.presence.text.learn_class", "tool", learn.ToolOf(s.Shape), "class", s.Class)
	}
	return c.Msg.Text("cli.presence.text.learn", "shape", s.Shape)
}
