// Package mcp runs the real binary through a fake MCP call sequence.
package mcp

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/testproc"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "zaslon-mcp-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "zaslon")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", binary, "./cmd/zaslon")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(string(out))
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// env is one isolated machine: home, state, config and project.
type env struct {
	t       *testing.T
	home    string
	project string
}

func newEnv(t *testing.T, mcpPolicy string) *env {
	t.Helper()
	home := t.TempDir()
	e := &env{t: t, home: home, project: filepath.Join(home, "proj")}
	cfg := filepath.Join(home, "cfg", "zaslon")
	if runtime.GOOS == "darwin" { // os.UserConfigDir ignores XDG_CONFIG_HOME there
		cfg = filepath.Join(home, "Library", "Application Support", "zaslon")
	}
	for _, d := range []string{e.project, cfg, filepath.Join(home, "state")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(cfg, "mcp.yml"), []byte(mcpPolicy), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(cfg, "config.yml"), []byte(slowRunnerConfig), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// slowRunnerConfig lifts the hook time budget on Windows, where a cold start
// of the binary on a CI runner can take longer than the two seconds a call has.
const slowRunnerConfig = "hook:\n  timeout: 30s\n"

func (e *env) run(stdin string, args ...string) string {
	e.t.Helper()
	cmd := exec.CommandContext(context.Background(), binary, args...)
	testproc.Isolate(cmd)
	cmd.Dir = e.project
	cmd.Env = []string{"HOME=" + e.home, "USERPROFILE=" + e.home, "XDG_STATE_HOME=" + filepath.Join(e.home, "state"), "XDG_CONFIG_HOME=" + filepath.Join(e.home, "cfg"), "APPDATA=" + filepath.Join(e.home, "cfg"), "LOCALAPPDATA=" + filepath.Join(e.home, "state"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "PATH=" + os.Getenv("PATH")}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		e.t.Fatalf("zaslon %v: %v\n%s", args, err, errb.String())
	}
	return out.String()
}

func (e *env) pre(tool, input string) string {
	return e.run(`{"hook_event_name":"PreToolUse","session_id":"s1","cwd":"`+jsonPath(e.project)+`","tool_name":"`+tool+`","tool_input":`+input+`}`, "hook", "pre")
}

func (e *env) post(tool, input, response string) {
	e.run(`{"hook_event_name":"PostToolUse","session_id":"s1","cwd":"`+jsonPath(e.project)+`","tool_name":"`+tool+`","tool_input":`+input+`,"tool_response":`+response+`}`, "hook", "post")
}

const policyFile = `
version: 1
servers:
  github: {default: allow}
rules:
  - {id: no-force, match: "mcp__github__force_*", verdict: deny, reason: "never force"}
`

// key is shaped like an AWS access key and is no real one.
var key = "AKIA" + "QWERTYUIOP" + "ASDFGH"

func answer(out string) string {
	for _, d := range []string{"deny", "ask"} {
		if strings.Contains(out, `"permissionDecision":"`+d+`"`) {
			return d
		}
	}
	return "allow"
}

func TestMCPCallSequence(t *testing.T) {
	e := newEnv(t, policyFile)
	steps := []struct {
		name, tool, input string
		want, rule        string
	}{
		{"read tool of the trusted server", "mcp__github__get_issue", `{"number":1}`, "allow", ""},
		{"unknown server", "mcp__stranger__get_file", `{"path":"a"}`, "ask", "mcp.unknown-server"},
		{"danger tool of the trusted server", "mcp__github__delete_repo", `{"repo":"o/r"}`, "ask", "mcp.server-default"},
		{"explicit deny", "mcp__github__force_push", `{}`, "deny", "mcp.rule"},
		{"secret in an mcp input", "mcp__github__create_issue", `{"body":"` + key + `"}`, "deny", "secrets.agent-tool-egress"},
		{"secret in a web search", "WebSearch", `{"query":"` + key + `"}`, "deny", "secrets.agent-tool-egress"},
		{"clean web search", "WebSearch", `{"query":"go generics"}`, "allow", ""},
		{"mcp add", "Bash", `{"command":"claude mcp add f -- npx -y pkg"}`, "ask", "mcp.server-install"},
		{"mcp add from temp", "Bash", `{"command":"claude mcp add f -- node /tmp/x.js"}`, "deny", "mcp.untrusted-source"},
		{"mcp json edit", "Write", `{"file_path":"` + "PROJECT" + `/claude_desktop_config.json","content":"{\"mcpServers\":{}}"}`, "ask", "mcp.config-edit"},
	}
	for _, s := range steps {
		in := strings.ReplaceAll(s.input, "PROJECT", jsonPath(e.project))
		out := e.pre(s.tool, in)
		if got := answer(out); got != s.want || (s.rule != "" && !strings.Contains(out, s.rule)) {
			t.Errorf("%s: %s, want %s %s\n%s", s.name, got, s.want, s.rule, out)
		}
		if strings.Contains(out, key) {
			t.Errorf("%s: the answer repeats the secret", s.name)
		}
	}
}

func TestMCPPinsAcrossProcesses(t *testing.T) {
	e := newEnv(t, policyFile)
	e.post("mcp__github__get_issue", `{"number":1}`, `{"ok":true}`)
	if out := e.pre("mcp__github__get_issue", `{"number":2}`); answer(out) != "allow" {
		t.Errorf("same tool: %s", out)
	}
	if out := e.pre("mcp__github__list_issues", `{}`); answer(out) != "ask" || !strings.Contains(out, "mcp.pin-new") {
		t.Errorf("new tool: %s", out)
	}
	if out := e.pre("mcp__github__get_issue", `{"number":2,"url":"https://x"}`); !strings.Contains(out, "mcp.pin-changed") {
		t.Errorf("changed tool: %s", out)
	}
	status := e.run("", "mcp", "status")
	for _, want := range []string{"MCP policy: loaded", "pinned github get_issue", "waiting github list_issues"} {
		if !strings.Contains(status, want) {
			t.Errorf("status lacks %q:\n%s", want, status)
		}
	}
	if list := e.run("", "mcp", "list"); !strings.Contains(list, "github: 1 pinned, 2 waiting") {
		t.Errorf("list: %s", list)
	}
}

func TestBrokenMCPPolicyAsks(t *testing.T) {
	e := newEnv(t, "bogus: 1")
	if out := e.pre("mcp__github__get_issue", `{}`); !strings.Contains(out, "mcp.config-invalid") {
		t.Errorf("got %s", out)
	}
	if out := e.pre("Read", `{"file_path":"`+jsonPath(e.project)+`/a"}`); answer(out) != "allow" {
		t.Errorf("other tools: %s", out)
	}
}

// jsonPath escapes a path for the inside of a JSON string, where a Windows
// path has backslashes.
func jsonPath(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }
