package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// A secret-shaped value is assembled at run time so the repository never
// holds a literal one.
var secretValue = "AKIA" + "QWERTYUIOP" + "ASDFGH"

func post(tool, toolInput, response string) string {
	return `{"hook_event_name":"PostToolUse","session_id":"s","cwd":"/w/proj","tool_name":"` + tool +
		`","tool_input":` + toolInput + `,"tool_response":` + response + `}`
}

func TestPostMarksTaint(t *testing.T) {
	tests := []struct {
		name     string
		doc      string
		wantKind string
		wantTier taint.Tier
	}{
		{"webfetch", post("WebFetch", `{"url":"https://x"}`, `{"result":"hi"}`), "web", taint.TierUntrusted},
		{"websearch", post("WebSearch", `{"query":"q"}`, `{"results":[]}`), "web", taint.TierUntrusted},
		{"mcp", post("mcp__srv__t", `{}`, `{"content":[]}`), "mcp", taint.TierUntrusted},
		{"powershell fetch", post("PowerShell", `{"command":"curl https://x.example"}`, `{"stdout":"x","stderr":""}`), "bash-network", taint.TierUntrusted},
		{"monitor fetch", post("Monitor", `{"command":"curl -N https://x.example/stream"}`, `{"taskId":"t1","timeoutMs":1000}`), "bash-network", taint.TierUntrusted},
		{"read outside project", post("Read", `{"file_path":"/etc/hosts"}`, `{"file":{}}`), "file", taint.TierSemi},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			res := r.ev.Post(context.Background(), input(t, tt.doc))
			if len(r.taint.marks) != 1 || r.taint.marks[0].Kind != tt.wantKind || r.taint.marks[0].Tier != tt.wantTier {
				t.Fatalf("marks = %+v", r.taint.marks)
			}
			if res.Changed || res.Warning != "" {
				t.Errorf("result = %+v", res)
			}
			if len(r.audit.entries) != 1 || r.audit.entries[0].Reason != "tainted" {
				t.Errorf("audit = %+v", r.audit.entries)
			}
		})
	}
}

func TestPostDoesNotMarkTrustedContent(t *testing.T) {
	for name, doc := range map[string]string{
		"read in project": post("Read", `{"file_path":"/work/proj/a.go"}`, `{"file":{}}`),
		"relative read":   strings.Replace(post("Read", `{"file_path":"a.go"}`, `{"file":{}}`), "/w/proj", "/work/proj", 1),
		"bash local":      post("Bash", `{"command":"ls -la && git status"}`, `{"stdout":"x","stderr":""}`),
		"bash empty":      post("Bash", `{}`, `{"stdout":"x","stderr":""}`),
		"bash dynamic":    post("Bash", `{"command":"$CMD https://x.example"}`, `{"stdout":"x","stderr":""}`),
		"monitor local":   post("Monitor", `{"command":"tail -f build.log"}`, `{"taskId":"t1","timeoutMs":1000}`),
		"monitor ws":      post("Monitor", `{"ws":{"url":"wss://x.example/f"}}`, `{"taskId":"t1","timeoutMs":1000}`),
		"edit":            post("Edit", `{"file_path":"/etc/x"}`, `{}`),
		"read no path":    post("Read", `{}`, `{}`),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.ev.Post(context.Background(), input(t, doc))
			if len(r.taint.marks) != 0 {
				t.Errorf("marked: %+v", r.taint.marks)
			}
		})
	}
}

func TestPostMarkFailureWarns(t *testing.T) {
	r := newRig(t)
	r.taint.markErr = errBoom
	res := r.ev.Post(context.Background(), input(t, post("WebFetch", `{}`, `{"a":"b"}`)))
	if !strings.Contains(res.Warning, "could not record") || !strings.Contains(res.Warning, "WebFetch") || len(r.errs) != 1 {
		t.Errorf("result %+v errs %v", res, r.errs)
	}
}

func TestPostBashReplacement(t *testing.T) {
	r := newRig(t)
	resp := mustJSON(t, map[string]any{"stdout": "token " + secretValue + " end", "stderr": "", "interrupted": false, "isImage": false, "extra": 12345678901234})
	res := r.ev.Post(context.Background(), input(t, post("Bash", `{"command":"env"}`, resp)))
	if !res.Changed || res.Warning != "" {
		t.Fatalf("result = %+v", res)
	}
	out := mustJSON(t, res.Replacement)
	if strings.Contains(out, secretValue) {
		t.Fatalf("the secret is still there: %s", out)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["interrupted"] != false || m["isImage"] != false || m["stderr"] != "" || !strings.Contains(m["stdout"].(string), "[REDACTED:") || !strings.Contains(out, "12345678901234") {
		t.Errorf("shape or values changed: %s", out)
	}
	e := r.audit.entries[len(r.audit.entries)-1]
	if e.Reason != "redacted" || !strings.Contains(e.Rule, "x1") || strings.Contains(mustJSON(t, e), secretValue) {
		t.Errorf("audit = %+v", e)
	}
	rep, changed := r.ev.PostToolUse(context.Background(), input(t, post("PowerShell", `{"command":"x"}`, resp)))
	if !changed || strings.Contains(mustJSON(t, rep), secretValue) {
		t.Errorf("PowerShell: changed %v %v", changed, rep)
	}
}

func TestPostMCPKeepsStructure(t *testing.T) {
	r := newRig(t)
	resp := mustJSON(t, map[string]any{"content": []any{map[string]any{"type": "text", "text": "k=" + secretValue}, 3}, "n": 1.5})
	res := r.ev.Post(context.Background(), input(t, post("mcp__srv__t", `{}`, resp)))
	if !res.Changed {
		t.Fatalf("result = %+v", res)
	}
	out := mustJSON(t, res.Replacement)
	if strings.Contains(out, secretValue) || !strings.Contains(out, `"type":"text"`) || !strings.Contains(out, `"n":1.5`) {
		t.Errorf("out = %s", out)
	}
	// An MCP tool may answer with a bare string.
	res = r.ev.Post(context.Background(), input(t, post("mcp__srv__t", `{}`, mustJSON(t, secretValue))))
	if s, ok := res.Replacement.(string); !res.Changed || !ok || strings.Contains(s, secretValue) {
		t.Errorf("string response: %+v", res)
	}
}

func TestPostUnknownShapesWarnInsteadOfReplacing(t *testing.T) {
	for name, doc := range map[string]string{
		"read":            post("Read", `{"file_path":"/work/proj/x"}`, mustJSON(t, map[string]any{"file": map[string]any{"content": secretValue}})),
		"grep":            post("Grep", `{"pattern":"x"}`, mustJSON(t, map[string]any{"content": secretValue})),
		"webfetch":        post("WebFetch", `{"url":"u"}`, mustJSON(t, map[string]any{"result": secretValue})),
		"agent":           post("Agent", `{}`, mustJSON(t, map[string]any{"content": []any{map[string]any{"type": "text", "text": secretValue}}})),
		"bash string":     post("Bash", `{"command":"x"}`, mustJSON(t, "error: "+secretValue)),
		"bash no stdout":  post("Bash", `{"command":"x"}`, mustJSON(t, map[string]any{"stderr": secretValue})),
		"bash non-object": post("Bash", `{"command":"x"}`, mustJSON(t, []string{secretValue})),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			res := r.ev.Post(context.Background(), input(t, doc))
			if res.Changed || res.Replacement != nil {
				t.Fatalf("replaced an output of unknown shape: %+v", res)
			}
			if !strings.Contains(res.Warning, "could not remove it") || strings.Contains(res.Warning, secretValue) {
				t.Errorf("warning = %q", res.Warning)
			}
			if r.audit.entries[len(r.audit.entries)-1].Reason != "redaction-unsupported" {
				t.Errorf("audit = %+v", r.audit.entries)
			}
		})
	}
}

func TestPostCleanOutputIsUntouched(t *testing.T) {
	for name, resp := range map[string]string{
		"object": `{"stdout":"hello","stderr":""}`, "string": `"fine"`, "null": `null`, "number": `3`, "empty": ``,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			doc := `{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"x"}`
			if resp != "" {
				doc += `,"tool_response":` + resp
			}
			res := r.ev.Post(context.Background(), input(t, doc+`}`))
			if res.Changed || res.Warning != "" || res.Replacement != nil {
				t.Errorf("result = %+v", res)
			}
		})
	}
}

func TestPostWarningsCombine(t *testing.T) {
	r := newRig(t)
	r.taint.markErr = errBoom
	res := r.ev.Post(context.Background(), input(t, post("mcp__srv__t", `{}`, mustJSON(t, map[string]any{"a": secretValue}))))
	if !res.Changed || !strings.Contains(res.Warning, "could not record") {
		t.Errorf("result = %+v", res)
	}
	r.taint.markErr = nil
	res = r.ev.Post(context.Background(), input(t, post("WebFetch", `{}`, mustJSON(t, map[string]any{"a": secretValue}))))
	if res.Changed || !strings.Contains(res.Warning, "WebFetch") || len(r.taint.marks) != 1 {
		t.Errorf("result = %+v", res)
	}
}

func TestSummarizeIsStable(t *testing.T) {
	if got := summarize(map[string]int{"b": 2, "a": 1}); got != "a x1, b x2" {
		t.Errorf("got %q", got)
	}
}

func FuzzRedactResponse(f *testing.F) {
	f.Add("Bash", []byte(`{"stdout":"x","stderr":""}`))
	f.Add("mcp__a__b", []byte(`[1,"`+secretValue+`",{"k":null}]`))
	f.Add("Read", []byte(`"`+secretValue+`"`))
	tools, err := loadToolCatalog(toolsYAML)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, tool string, raw []byte) {
		rep, counts, out := redactResponse(tools, tool, json.RawMessage(raw))
		switch out {
		case outReplaced:
			if rep == nil || len(counts) == 0 {
				t.Fatal("replaced without findings")
			}
			if _, err := json.Marshal(rep); err != nil {
				t.Fatalf("replacement is not encodable: %v", err)
			}
		case outUnsupported:
			if rep != nil || len(counts) == 0 {
				t.Fatal("unsupported with a replacement")
			}
		case outNone:
		}
	})
}
