package mcpanalyst

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// The three tools. The names are part of the protocol.
const (
	toolQuery     = "query"
	toolExplain   = "explain"
	toolDraftRule = "draft_rule"
)

// toolNames lists the tools in the order of tools/list.
func toolNames() []string { return []string{toolQuery, toolExplain, toolDraftRule} }

// Judgement is the verdict of one call under the current rules.
type Judgement struct {
	Verdict string `json:"verdict"`
	Rule    string `json:"rule"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// ExplainInput is one call to judge: a shell command, or a tool with its whole
// input object.
type ExplainInput struct {
	Command string
	Tool    string
	Input   map[string]any
	Cwd     string
	Taint   string
}

// Source is what the tools read from. The dashboard backend implements all of
// it, so the tools share its views, limits and rule engine.
type Source interface {
	QueryViews(ctx context.Context) (uiapi.QueryViews, error)
	Query(ctx context.Context, in uiapi.QueryRequest) (uiapi.QueryResult, error)
	Explain(ctx context.Context, in ExplainInput) (Judgement, error)
	ValidateRules(ctx context.Context, text string) (uiapi.RuleValidation, error)
	TryRule(ctx context.Context, in uiapi.RuleTryRequest) (uiapi.RuleTry, error)
}

// toolError is a failure the model should see as the result of the call, with
// isError set, and not as a protocol error.
type toolError struct{ msg string }

func (e toolError) Error() string { return e.msg }

func badArgs(format string, a ...any) error { return toolError{fmt.Sprintf(format, a...)} }

// decodeArgs reads the arguments strictly: an unknown field is a mistake the
// model should hear about, not something to ignore.
func decodeArgs(raw json.RawMessage, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage("{}")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return badArgs("the arguments are not valid: %v", err)
	}
	return nil
}

// sourceError words an error of the source. A guard error keeps its message,
// which is written for a person; anything else is not shown.
func sourceError(err error) error {
	var apiErr *uiapi.Error
	if errors.As(err, &apiErr) {
		return toolError{apiErr.Message}
	}
	if err != nil {
		return toolError{"the request could not be completed"}
	}
	return nil
}

type queryArgs struct {
	SQL   string `json:"sql"`
	Limit int    `json:"limit"`
}

func (s *Server) callQuery(ctx context.Context, raw json.RawMessage) (any, error) {
	var a queryArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if strings.TrimSpace(a.SQL) == "" {
		return nil, badArgs("sql is required")
	}
	if a.Limit < 0 {
		return nil, badArgs("limit must not be negative")
	}
	res, err := s.src.Query(ctx, uiapi.QueryRequest{SQL: a.SQL, Limit: a.Limit})
	if err != nil {
		return nil, sourceError(err)
	}
	return res, nil
}

type explainArgs struct {
	Command string         `json:"command"`
	Tool    string         `json:"tool"`
	Input   map[string]any `json:"input"`
	Cwd     string         `json:"cwd"`
	Taint   string         `json:"taint"`
}

func (s *Server) callExplain(ctx context.Context, raw json.RawMessage) (any, error) {
	var a explainArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := a.check(s.cfg.Limits.MaxCommandBytes); err != nil {
		return nil, err
	}
	res, err := s.src.Explain(ctx, ExplainInput(a))
	if err != nil {
		return nil, sourceError(err)
	}
	return res, nil
}

// check says what is wrong with the arguments, if anything.
func (a explainArgs) check(maxCommand int) error {
	byTool := a.Tool != "" || a.Input != nil
	switch {
	case byTool && a.Command != "":
		return badArgs("give either command or tool with input, not both")
	case byTool && (a.Tool == "" || a.Input == nil):
		return badArgs("a tool call needs both tool and input")
	case !byTool && strings.TrimSpace(a.Command) == "":
		return badArgs("give a command, or a tool with its input")
	case len(a.Command) > maxCommand:
		return badArgs("the command is longer than %d bytes", maxCommand)
	}
	return nil
}

type draftArgs struct {
	Text string   `json:"text"`
	Try  []string `json:"try"`
}

// tried is the verdict of one command under the draft.
type tried struct {
	Command        string `json:"command"`
	Verdict        string `json:"verdict"`
	Rule           string `json:"rule"`
	Reason         string `json:"reason"`
	CurrentVerdict string `json:"current_verdict"`
	CurrentRule    string `json:"current_rule"`
	Changed        bool   `json:"changed"`
}

type draftResult struct {
	// Text is the draft as given. It is only text: nothing was written.
	Text       string               `json:"text"`
	Saved      bool                 `json:"saved"`
	Validation uiapi.RuleValidation `json:"validation"`
	Try        []tried              `json:"try"`
}

// check says what is wrong with the arguments, if anything.
func (a draftArgs) check(cfg Config) error {
	l := cfg.Limits
	switch {
	case strings.TrimSpace(a.Text) == "":
		return badArgs("text is required: the YAML of the draft")
	case len(a.Text) > l.MaxDraftBytes:
		return badArgs("the draft is longer than %d bytes", l.MaxDraftBytes)
	case len(a.Try) > l.MaxTryCommands:
		return badArgs("try takes at most %d commands", l.MaxTryCommands)
	}
	for _, c := range a.Try {
		if strings.TrimSpace(c) == "" || len(c) > l.MaxCommandBytes {
			return badArgs("each command to try must be non-empty and at most %d bytes", l.MaxCommandBytes)
		}
	}
	return nil
}

func (s *Server) callDraft(ctx context.Context, raw json.RawMessage) (any, error) {
	var a draftArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := a.check(s.cfg); err != nil {
		return nil, err
	}
	out := draftResult{Text: a.Text, Try: []tried{}}
	v, err := s.src.ValidateRules(ctx, a.Text)
	if err != nil {
		return nil, sourceError(err)
	}
	if v.Errors == nil {
		v.Errors = []uiapi.RuleError{}
	}
	out.Validation = v
	// A draft that does not validate is not judged: the engine would only
	// report the same error for every command.
	if !v.OK {
		return out, nil
	}
	for _, c := range a.Try {
		t, err := s.src.TryRule(ctx, uiapi.RuleTryRequest{Text: a.Text, Command: c})
		if err != nil {
			return nil, sourceError(err)
		}
		out.Try = append(out.Try, tried{Command: c, Verdict: t.Verdict, Rule: t.Rule, Reason: t.Reason, CurrentVerdict: t.CurrentVerdict, CurrentRule: t.CurrentRule, Changed: t.Changed})
	}
	return out, nil
}

// schemas are the input schemas of the tools.
func schemas() map[string]map[string]any {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	obj := func(props map[string]any, required ...string) map[string]any {
		m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	return map[string]map[string]any{
		toolQuery: obj(map[string]any{
			"sql":   str("One SELECT statement over the views."),
			"limit": map[string]any{"type": "integer", "minimum": 0, "description": "Most rows to return. Capped by the server."},
		}, "sql"),
		toolExplain: obj(map[string]any{
			"command": str("A shell command, judged as a Bash call."),
			"tool":    str("A tool name such as Read or Write, with input."),
			"input":   map[string]any{"type": "object", "description": "The whole input object of the tool call."},
			"cwd":     str("Directory the call runs in."),
			"taint":   str("Provenance state: none, tainted or similar, as for zaslon explain --taint."),
		}),
		toolDraftRule: obj(map[string]any{
			"text": str("The complete YAML of the policy draft."),
			"try": map[string]any{
				"type": "array", "items": map[string]any{"type": "string"},
				"description": "Shell commands to judge under the draft and under the current rules.",
			},
		}, "text"),
	}
}
