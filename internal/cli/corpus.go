package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
)

// Case is one line of a corpus file for `zaslon test`. The file is JSON Lines:
// one object per line, blank lines and lines starting with "#" are skipped,
// unknown fields are an error.
//
// Fields:
//
//	id               unique name of the case, required
//	class            bypass class or topic, free text, shown in reports
//	source           where the case comes from (rule id, issue, paper), free text
//	tool             host tool name, required (Bash, Read, Edit, Write, Grep, Glob, WebFetch, mcp__x__y, ...)
//	input            the tool input exactly as the host sends it, an object
//	command          shortcut: sets input.command when input has none
//	file_path        shortcut: sets input.file_path
//	path             shortcut: sets input.path
//	pattern          shortcut: sets input.pattern
//	url              shortcut: sets input.url
//	cwd              working directory of the call, default the process directory
//	taint            session trust: none (default), semi or untrusted
//	expected_verdict allow, ask or deny, required
//	expected_rule    id of the deciding rule, empty means "not checked"
//	known_gap        true for a bypass Zaslon does not stop: a mismatch is
//	                 reported as a known gap and does not fail the run, a match
//	                 is reported as fixed so the flag can be removed
type Case struct {
	ID              string         `json:"id"`
	Class           string         `json:"class"`
	Source          string         `json:"source"`
	Tool            string         `json:"tool"`
	Input           map[string]any `json:"input"`
	Command         string         `json:"command"`
	FilePath        string         `json:"file_path"`
	Path            string         `json:"path"`
	Pattern         string         `json:"pattern"`
	URL             string         `json:"url"`
	Cwd             string         `json:"cwd"`
	Taint           string         `json:"taint"`
	ExpectedVerdict string         `json:"expected_verdict"`
	ExpectedRule    string         `json:"expected_rule"`
	KnownGap        bool           `json:"known_gap"`
}

// maxCorpusLine bounds one line of a corpus file.
const maxCorpusLine = 1 << 20

// corpusCmd is `zaslon test FILE.jsonl` and `zaslon test --rules PATH`.
type corpusCmd struct{ shared }

func (c corpusCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("test")
	var rules string
	fs.StringVar(&rules, "rules", "", "")
	if done, code := c.parse(fs, args, "cli.usage.test"); done {
		return code
	}
	if rules != "" {
		if fs.NArg() != 0 {
			return c.usageError("cli.usage.test", "")
		}
		return c.runRules(rules)
	}
	if fs.NArg() != 1 {
		return c.usageError("cli.usage.test", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	data, err := c.FS.ReadFile(fs.Arg(0))
	if err != nil {
		return c.fail(err)
	}
	judge, err := c.engine(res.Config, false)
	if err != nil {
		return c.fail(err)
	}
	return c.runCorpus(judge, data)
}

type corpusTotals struct{ total, failed, gaps, fixed int }

func (c corpusCmd) runCorpus(judge app.Judge, data []byte) int {
	var t corpusTotals
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), maxCorpusLine)
	seen := map[string]bool{}
	for line := 1; sc.Scan(); line++ {
		text := bytes.TrimSpace(sc.Bytes())
		if len(text) == 0 || text[0] == '#' {
			continue
		}
		tc, err := parseCase(text, c.Msg)
		if err == nil && seen[tc.ID] {
			err = errors.New(c.Msg.Text("cli.test.err_duplicate_id"))
		}
		if err != nil {
			c.printf(c.Out, "cli.test.bad_line", "line", strconv.Itoa(line), "error", err.Error())
			t.total++
			t.failed++
			continue
		}
		seen[tc.ID] = true
		c.check(judge, tc, &t)
	}
	if err := sc.Err(); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.test.summary", "total", strconv.Itoa(t.total), "failed", strconv.Itoa(t.failed),
		"gaps", strconv.Itoa(t.gaps), "fixed", strconv.Itoa(t.fixed))
	if t.failed > 0 {
		return ExitFail
	}
	return ExitOK
}

// parseCase decodes and validates one line.
// text resolves the catalog wording of a validation error.
func parseCase(line []byte, msg messages.Messages) (Case, error) {
	var tc Case
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(&tc); err != nil {
		return tc, err //nolint:wrapcheck // the decoder error is already specific
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return tc, errors.New(msg.Text("cli.test.err_data_after"))
	}
	switch {
	case tc.ID == "":
		return tc, errors.New(msg.Text("cli.test.err_missing_id"))
	case tc.Tool == "":
		return tc, errors.New(msg.Text("cli.test.err_missing_tool"))
	}
	switch policy.Verdict(tc.ExpectedVerdict) {
	case policy.Allow, policy.Ask, policy.Deny:
	default:
		return tc, errors.New(msg.Text("cli.test.err_bad_verdict"))
	}
	if _, ok := taintState(orNone(tc.Taint)); !ok {
		return tc, errors.New(msg.Text("cli.test.err_bad_taint"))
	}
	return tc, nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// input merges the shortcut fields into the tool input.
func (tc Case) input() map[string]any {
	in := map[string]any{}
	for k, v := range tc.Input {
		in[k] = v
	}
	for k, v := range map[string]string{"command": tc.Command, "file_path": tc.FilePath, "path": tc.Path, "pattern": tc.Pattern, "url": tc.URL} {
		if _, has := in[k]; !has && v != "" {
			in[k] = v
		}
	}
	return in
}

func (c corpusCmd) check(judge app.Judge, tc Case, t *corpusTotals) {
	t.total++
	cwd := tc.Cwd
	if cwd == "" {
		cwd = c.Platform.Cwd
	}
	call := app.BuildCall(hook.Input{HookEventName: hook.EventPreToolUse, ToolName: tc.Tool, ToolInput: tc.input(), Cwd: cwd, SessionID: "corpus"},
		app.CallContext{Home: c.Platform.Home})
	st, _ := taintState(orNone(tc.Taint))
	d := judge.Evaluate(call, st)
	ok := string(d.Verdict) == tc.ExpectedVerdict && (tc.ExpectedRule == "" || d.RuleID == tc.ExpectedRule)
	switch {
	case ok && tc.KnownGap:
		t.fixed++
		c.printf(c.Out, "cli.test.fixed", "id", tc.ID)
	case ok:
	case tc.KnownGap:
		t.gaps++
	default:
		t.failed++
		c.printf(c.Out, "cli.test.mismatch", "id", tc.ID, "class", tc.Class,
			"want", tc.ExpectedVerdict, "want_rule", tc.ExpectedRule, "got", string(d.Verdict), "got_rule", d.RuleID)
	}
}
