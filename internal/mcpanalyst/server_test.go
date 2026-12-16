package mcpanalyst

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// fakeSource records what the tools ask for and answers from fixed values.
type fakeSource struct {
	queried   []uiapi.QueryRequest
	explained []ExplainInput
	validated []string
	tried     []uiapi.RuleTryRequest
	queryErr  error
	valid     bool
}

func (f *fakeSource) QueryViews(context.Context) (uiapi.QueryViews, error) {
	return uiapi.QueryViews{MaxRows: 100, TimeoutMs: 500, Views: []uiapi.View{{Name: "calls", Columns: []uiapi.ViewColumn{{Name: "verdict"}, {Name: "rule"}}}}}, nil
}

func (f *fakeSource) Query(_ context.Context, in uiapi.QueryRequest) (uiapi.QueryResult, error) {
	f.queried = append(f.queried, in)
	if f.queryErr != nil {
		return uiapi.QueryResult{}, f.queryErr
	}
	return uiapi.QueryResult{Columns: []string{"verdict"}, Rows: [][]any{{"deny"}}}, nil
}

func (f *fakeSource) Explain(_ context.Context, in ExplainInput) (Judgement, error) {
	f.explained = append(f.explained, in)
	return Judgement{Verdict: "deny", Rule: "r.x", Reason: "because", Message: "m"}, nil
}

func (f *fakeSource) ValidateRules(_ context.Context, text string) (uiapi.RuleValidation, error) {
	f.validated = append(f.validated, text)
	if f.valid {
		return uiapi.RuleValidation{OK: true, Rules: 1}, nil
	}
	return uiapi.RuleValidation{Errors: []uiapi.RuleError{{Line: 2, Message: "bad"}}}, nil
}

func (f *fakeSource) TryRule(_ context.Context, in uiapi.RuleTryRequest) (uiapi.RuleTry, error) {
	f.tried = append(f.tried, in)
	return uiapi.RuleTry{Verdict: "deny", Rule: "r.new", CurrentVerdict: "allow", Changed: true}, nil
}

func newServer(t *testing.T, src Source) *Server {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, src, "1.2.3")
}

// exchange sends the lines and returns the decoded answers.
func exchange(t *testing.T, s *Server, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("answer is not JSON: %q", l)
		}
		got = append(got, m)
	}
	return got
}

func call(name, args string) string {
	return `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func resultOf(t *testing.T, m map[string]any) (text string, isErr bool) {
	t.Helper()
	res, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", m)
	}
	content := res["content"].([]any)[0].(map[string]any)
	return content["text"].(string), res["isError"].(bool)
}

func TestRoundTrip(t *testing.T) {
	src := &fakeSource{valid: true}
	got := exchange(t, newServer(t, src),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		call("query", `{"sql":"SELECT 1"}`),
	)
	if len(got) != 4 {
		t.Fatalf("want 4 answers (the notification gets none), got %d: %v", len(got), got)
	}
	init := got[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || init["serverInfo"].(map[string]any)["version"] != "1.2.3" {
		t.Errorf("initialize = %v", init)
	}
	tools := got[2]["result"].(map[string]any)["tools"].([]any)
	names := make([]string, 0, len(tools))
	for _, tl := range tools {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "query,explain,draft_rule" {
		t.Errorf("tools = %v", names)
	}
	if d := tools[0].(map[string]any)["description"].(string); !strings.Contains(d, "calls(verdict, rule)") {
		t.Errorf("query description lacks the views: %q", d)
	}
	text, isErr := resultOf(t, got[3])
	if isErr || !strings.Contains(text, `"deny"`) {
		t.Errorf("query = %q, %v", text, isErr)
	}
	if got[3]["result"].(map[string]any)["structuredContent"] == nil {
		t.Error("no structured content")
	}
}

func TestInitializeFallsBackToNewest(t *testing.T) {
	got := exchange(t, newServer(t, &fakeSource{}), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if v := got[0]["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Errorf("version = %v", v)
	}
}

func TestProtocolErrors(t *testing.T) {
	tests := []struct {
		name string
		line string
		code float64
		id   any
	}{
		{"not json", `{nope`, -32700, nil},
		{"batch", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, -32600, nil},
		{"wrong version", `{"jsonrpc":"1.0","id":4,"method":"ping"}`, -32600, float64(4)},
		{"no method", `{"jsonrpc":"2.0","id":5}`, -32600, float64(5)},
		{"null id", `{"jsonrpc":"2.0","id":null,"method":"ping"}`, -32600, nil},
		{"fractional id", `{"jsonrpc":"2.0","id":1.5,"method":"ping"}`, -32600, nil},
		{"object id", `{"jsonrpc":"2.0","id":{},"method":"ping"}`, -32600, nil},
		{"unknown method", `{"jsonrpc":"2.0","id":"a","method":"resources/list"}`, -32601, "a"},
		{"call without name", `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{}}`, -32602, float64(6)},
		{"unknown tool", call("drop_table", `{}`), -32602, float64(7)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := exchange(t, newServer(t, &fakeSource{}), tc.line)
			if len(got) != 1 {
				t.Fatalf("answers = %v", got)
			}
			e := got[0]["error"].(map[string]any)
			if e["code"] != tc.code || got[0]["id"] != tc.id {
				t.Errorf("answer = %v", got[0])
			}
		})
	}
}

func TestOversizedMessageIsRefusedAndNextOneRuns(t *testing.T) {
	cfg, _ := DefaultConfig()
	cfg.Limits.MaxMessageBytes = 1024
	s := New(cfg, &fakeSource{}, "v")
	big := `{"jsonrpc":"2.0","id":1,"method":"ping","params":"` + strings.Repeat("x", 5000) + `"}`
	got := exchange(t, s, big, `{"jsonrpc":"2.0","id":2,"method":"ping"}`)
	if len(got) != 2 || got[0]["error"] == nil || got[1]["result"] == nil {
		t.Errorf("answers = %v", got)
	}
}

func TestQueryTool(t *testing.T) {
	tests := []struct {
		name    string
		args    string
		err     error
		wantErr string
		wantReq *uiapi.QueryRequest
	}{
		{"statement and limit", `{"sql":"SELECT 1","limit":5}`, nil, "", &uiapi.QueryRequest{SQL: "SELECT 1", Limit: 5}},
		{"missing sql", `{}`, nil, "sql is required", nil},
		{"negative limit", `{"sql":"SELECT 1","limit":-1}`, nil, "negative", nil},
		{"unknown argument", `{"sql":"SELECT 1","write":true}`, nil, "not valid", nil},
		{"refused statement keeps its message", `{"sql":"DROP TABLE x"}`, uiapi.Fail(uiapi.CodeBadRequest, "only SELECT is allowed"), "only SELECT is allowed", &uiapi.QueryRequest{SQL: "DROP TABLE x"}},
		{"internal error is not shown", `{"sql":"SELECT 1"}`, errors.New("open /secret/path: denied"), "could not be completed", &uiapi.QueryRequest{SQL: "SELECT 1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := &fakeSource{queryErr: tc.err}
			got := exchange(t, newServer(t, src), call("query", tc.args))
			text, isErr := resultOf(t, got[0])
			if (tc.wantErr != "") != isErr || !strings.Contains(text, tc.wantErr) {
				t.Errorf("text = %q, isError = %v", text, isErr)
			}
			if strings.Contains(text, "/secret/path") {
				t.Error("internal detail leaked")
			}
			switch {
			case tc.wantReq == nil && len(src.queried) != 0:
				t.Errorf("source was asked: %v", src.queried)
			case tc.wantReq != nil && (len(src.queried) != 1 || src.queried[0] != *tc.wantReq):
				t.Errorf("source got %v", src.queried)
			}
		})
	}
}

func TestExplainTool(t *testing.T) {
	tests := []struct {
		name    string
		args    string
		wantErr string
		want    ExplainInput
	}{
		{"command", `{"command":"rm -rf /","cwd":"/w"}`, "", ExplainInput{Command: "rm -rf /", Cwd: "/w"}},
		{"tool with input", `{"tool":"Read","input":{"file_path":"/etc/passwd"},"taint":"none"}`, "", ExplainInput{Tool: "Read", Input: map[string]any{"file_path": "/etc/passwd"}, Taint: "none"}},
		{"nothing", `{}`, "give a command", ExplainInput{}},
		{"both", `{"command":"ls","tool":"Read","input":{}}`, "not both", ExplainInput{}},
		{"tool without input", `{"tool":"Read"}`, "both tool and input", ExplainInput{}},
		{"input without tool", `{"input":{}}`, "both tool and input", ExplainInput{}},
		{"too long", `{"command":"` + strings.Repeat("a", 20000) + `"}`, "longer than", ExplainInput{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := &fakeSource{}
			got := exchange(t, newServer(t, src), call("explain", tc.args))
			text, isErr := resultOf(t, got[0])
			if tc.wantErr != "" {
				if !isErr || !strings.Contains(text, tc.wantErr) || len(src.explained) != 0 {
					t.Errorf("text = %q, isError = %v, asked = %v", text, isErr, src.explained)
				}
				return
			}
			if isErr || !strings.Contains(text, `"verdict":"deny"`) || !strings.Contains(text, `"reason":"because"`) {
				t.Errorf("text = %q", text)
			}
			if len(src.explained) != 1 || src.explained[0].Command != tc.want.Command || src.explained[0].Tool != tc.want.Tool || src.explained[0].Cwd != tc.want.Cwd || src.explained[0].Taint != tc.want.Taint {
				t.Errorf("asked = %+v", src.explained)
			}
		})
	}
}

func TestDraftRuleTool(t *testing.T) {
	const text = "rules:\\n  - id: x"
	tests := []struct {
		name      string
		args      string
		valid     bool
		wantErr   string
		wantTried int
		wantValid bool
	}{
		{"valid draft with a command", `{"text":"` + text + `","try":["ls","rm x"]}`, true, "", 2, true},
		{"valid draft without commands", `{"text":"` + text + `"}`, true, "", 0, true},
		{"invalid draft reports errors and judges nothing", `{"text":"` + text + `","try":["ls"]}`, false, "", 0, false},
		{"no text", `{"try":["ls"]}`, true, "text is required", 0, false},
		{"empty command", `{"text":"` + text + `","try":[" "]}`, true, "non-empty", 0, false},
		{"too many commands", `{"text":"` + text + `","try":["1","2","3","4","5","6","7","8","9","10","11"]}`, true, "at most 10", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := &fakeSource{valid: tc.valid}
			got := exchange(t, newServer(t, src), call("draft_rule", tc.args))
			out, isErr := resultOf(t, got[0])
			if tc.wantErr != "" {
				if !isErr || !strings.Contains(out, tc.wantErr) || len(src.validated) != 0 {
					t.Errorf("text = %q, isError = %v", out, isErr)
				}
				return
			}
			var res draftResult
			if err := json.Unmarshal([]byte(out), &res); err != nil || isErr {
				t.Fatalf("text = %q, err = %v", out, err)
			}
			if res.Validation.OK != tc.wantValid || len(res.Try) != tc.wantTried || res.Saved || !strings.Contains(res.Text, "id: x") {
				t.Errorf("result = %+v", res)
			}
			if len(src.tried) != tc.wantTried {
				t.Errorf("TryRule calls = %d", len(src.tried))
			}
			for _, r := range src.tried {
				if r.Text == "" {
					t.Error("the draft was not passed to the engine")
				}
			}
		})
	}
}

func TestResultTooLarge(t *testing.T) {
	cfg, _ := DefaultConfig()
	cfg.Limits.MaxResultBytes = 1024
	src := &bigSource{}
	got := exchange(t, New(cfg, src, "v"), call("query", `{"sql":"SELECT 1"}`))
	text, isErr := resultOf(t, got[0])
	if !isErr || !strings.Contains(text, "larger than") {
		t.Errorf("text = %q, %v", text, isErr)
	}
}

type bigSource struct{ fakeSource }

func (bigSource) Query(context.Context, uiapi.QueryRequest) (uiapi.QueryResult, error) {
	return uiapi.QueryResult{Columns: []string{"a"}, Rows: [][]any{{strings.Repeat("x", 4096)}}}, nil
}

func TestConfigValidation(t *testing.T) {
	if _, err := ParseConfig([]byte("version: 1\nunknown: 1\n")); err == nil {
		t.Error("an unknown key was accepted")
	}
	if _, err := ParseConfig([]byte("version: 1\nserver_name: x\nprotocol_versions: [a]\nlimits: {max_message_bytes: 2048, max_result_bytes: 2048, max_draft_bytes: 1, max_try_commands: 1, max_command_bytes: 1}\n")); err == nil {
		t.Error("a config without tool texts was accepted")
	}
}
