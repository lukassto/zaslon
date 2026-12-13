package cli

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/version"
)

// match is `--match`: the suggestion that fits one call, or none. Every
// problem ends in "no suggestion": an index that cannot be built, a state that
// cannot be read, a call that cannot be judged.
func (c learnCmd) match(cfg config.Config, o learnOpts) int {
	in, err := c.matchInput()
	if err != nil {
		return c.failJSON(o, learn.CodeBadInput, err)
	}
	doc, ok := c.matchCall(cfg, in)
	out := learn.MatchOut{Schema: learn.Schema}
	if ok {
		out.Match = &doc
	}
	return c.jsonOut(out, ExitOK)
}

// matchInput reads one hook-shaped call from stdin. A document without
// hook_event_name is read as a PreToolUse call, because the client only has
// the call.
func (c learnCmd) matchInput() (hook.Input, error) {
	return parseMatchInput(c.In)
}

// parseMatchInput is the parser of the stdin call of `--match`.
func parseMatchInput(r io.Reader) (hook.Input, error) {
	data, err := io.ReadAll(io.LimitReader(r, hook.MaxInputBytes+1))
	if err != nil {
		return hook.Input{}, err //nolint:wrapcheck // the caller prints the read error as it is
	}
	if len(data) > hook.MaxInputBytes {
		return hook.Input{}, hook.ErrInputTooLarge
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) == nil && raw != nil { // "null" decodes to a nil map
		if _, has := raw["hook_event_name"]; !has {
			raw["hook_event_name"] = json.RawMessage(`"PreToolUse"`)
			if patched, merr := json.Marshal(raw); merr == nil {
				data = patched
			}
		}
	}
	in, err := hook.ParseInputBytes(data)
	if err != nil {
		return hook.Input{}, err
	}
	if in.ToolName == "" || in.SessionID == "" {
		return hook.Input{}, errors.New("tool_name and session_id are required")
	}
	return in, nil
}

// matchCall finds the suggestion for a call, or reports false.
func (c learnCmd) matchCall(cfg config.Config, in hook.Input) (learn.SuggestionDoc, bool) {
	lc, err := learn.DefaultConfig()
	if err != nil {
		return learn.SuggestionDoc{}, false
	}
	ac, err := c.approvalConfig()
	if err != nil {
		return learn.SuggestionDoc{}, false
	}
	// A session that saw untrusted content never matches: the approval would not
	// apply to it either. A taint state that cannot be read counts as tainted.
	if st, _ := c.openTaint(cfg).Get(in.SessionID); st.Tainted {
		return learn.SuggestionDoc{}, false
	}
	a, ok := c.askOf(cfg, ac, in)
	if !ok {
		return learn.SuggestionDoc{}, false
	}
	res, ok := c.indexedSuggestions(cfg, lc, ac)
	if !ok {
		return learn.SuggestionDoc{}, false
	}
	s, ok := res.FindSuggestion(a.rule, a.shape, a.project)
	if !ok || !c.confirmedByLog(cfg, lc, ac, s) {
		return learn.SuggestionDoc{}, false
	}
	if st, err := c.learnState(cfg, lc); err != nil || st.Hidden(c.Now())[s.ID] {
		return learn.SuggestionDoc{}, false
	}
	return c.docOf(s, lc, ac), true
}

// confirmedByLog reads the audit log itself and checks that the suggestion
// the index showed is one it holds. It decodes the lines without the hash
// check, so it stays fast, and it runs only for a hit, which is rare against
// the calls that match nothing. It keeps a planted index from
// putting a suggestion on a screen: the index can only hide one.
func (c learnCmd) confirmedByLog(cfg config.Config, lc learn.Config, ac approval.Config, s learn.Suggestion) bool {
	path, err := c.auditPath(cfg)
	if err != nil {
		return false
	}
	var entries []audit.Entry
	if audit.ScanLoose(path, func(e audit.Entry) { entries = append(entries, e) }) != nil {
		return false
	}
	_, ok := learn.Suggest(learn.Tally(entries, lc, ac, c.Now()), lc, ac).FindID(s.ID)
	return ok
}

// askedCall is the rule, the shape and the project of an ask that a
// suggestion could cover.
type askedCall struct{ rule, shape, project string }

// askOf judges the call like the hook does and returns the ask that an
// approval, or the classification of an unlisted tool, could lower.
func (c learnCmd) askOf(cfg config.Config, ac approval.Config, in hook.Input) (askedCall, bool) {
	call := app.BuildCall(in, app.CallContext{Home: c.Platform.Home, ProjectDir: projectOfInput(in)})
	if call.Subagent() {
		return askedCall{}, false
	}
	if unlisted(in) {
		rule, shape, ok := c.unknownAsk(cfg, in, call.ProjectDir)
		return askedCall{rule, shape, call.ProjectDir}, ok
	}
	wrappers, err := c.wrappers(cfg)
	if err != nil {
		return askedCall{}, false
	}
	shape, ok := approval.NewShaperWith(ac, wrappers).Shape(approval.Call{Tool: call.Tool, Command: call.Command, URL: call.URL, HasPath: len(call.Paths) > 0})
	if !ok {
		return askedCall{}, false
	}
	judge, err := c.engine(cfg, false)
	if err != nil {
		return askedCall{}, false
	}
	d := judge.Evaluate(call, taint.State{})
	if d.Verdict != policy.Ask || !ac.Eligible(d.RuleID) {
		return askedCall{}, false
	}
	return askedCall{d.RuleID, shape, call.ProjectDir}, true
}

// indexedSuggestions refreshes the index and runs the evidence rules over it.
func (c learnCmd) indexedSuggestions(cfg config.Config, lc learn.Config, ac approval.Config) (learn.Result, bool) {
	dir, err := c.stateDir(cfg)
	if err != nil {
		return learn.Result{}, false
	}
	log, err := c.auditPath(cfg)
	if err != nil {
		return learn.Result{}, false
	}
	x := learn.Indexer{FS: c.FS, File: filepath.Join(dir, lc.UI.IndexFile), Log: log, Binary: version.Version, AC: ac, Cfg: lc}
	idx, err := x.Refresh(c.Now())
	if err != nil {
		return learn.Result{}, false
	}
	return learn.Suggest(learn.Tally(idx.Entries(), lc, ac, c.Now()), lc, ac), true
}

// projectOfInput is the project directory a client names, or the working
// directory of the call.
func projectOfInput(in hook.Input) string {
	if p, is := in.Extra["project_dir"]; is {
		var dir string
		if json.Unmarshal(p, &dir) == nil && dir != "" {
			return dir
		}
	}
	return in.Cwd
}
