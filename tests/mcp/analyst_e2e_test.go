package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/testproc"
)

// buildUI builds zaslon-ui next to the zaslon binary, where `zaslon mcp
// analyst` looks for it. Both report the version "dev", so they match.
func buildUI(t *testing.T) {
	t.Helper()
	name := "zaslon-ui"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	out := filepath.Join(filepath.Dir(binary), name)
	if _, err := os.Stat(out); err == nil {
		return
	}
	cmd := exec.CommandContext(context.Background(), "go", "build", "-o", out, "./cmd/zaslon-ui")
	cmd.Dir = filepath.Join("..", "..")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build zaslon-ui: %v\n%s", err, b)
	}
}

// runAnalyst starts `zaslon mcp analyst` with extra environment variables,
// feeds stdin and returns standard output, standard error and the exit error.
func (e *env) runAnalyst(stdin string, extra ...string) (stdout, stderr string, err error) {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "mcp", "analyst")
	testproc.Isolate(cmd)
	cmd.Dir = e.project
	cmd.Env = append([]string{"HOME=" + e.home, "USERPROFILE=" + e.home, "XDG_STATE_HOME=" + filepath.Join(e.home, "state"), "XDG_CONFIG_HOME=" + filepath.Join(e.home, "cfg"), "APPDATA=" + filepath.Join(e.home, "cfg"), "LOCALAPPDATA=" + filepath.Join(e.home, "state"), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT"), "PATH=" + os.Getenv("PATH")}, extra...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	return out.String(), errb.String(), err
}

func (e *env) configDir() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(e.home, "Library", "Application Support", "zaslon")
	}
	return filepath.Join(e.home, "cfg", "zaslon")
}

func (e *env) setAnalyst(on bool) {
	e.t.Helper()
	v := "false"
	if on {
		v = "true"
	}
	body := "mcp:\n  analyst:\n    enabled: " + v + "\n"
	if runtime.GOOS == "windows" {
		body += slowRunnerConfig
	}
	if err := os.WriteFile(filepath.Join(e.configDir(), "config.yml"), []byte(body), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func rpc(id int, method, params string) string {
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"` + method + `","params":` + params + `}`
}

func toolCall(id int, name, args string) string {
	return rpc(id, "tools/call", `{"name":"`+name+`","arguments":`+args+`}`)
}

// TestAnalystServerOverStdio runs the real binaries: initialize, tools/list and
// one call of each tool against a temp home whose audit log the hook wrote.
func TestAnalystServerOverStdio(t *testing.T) {
	buildUI(t)
	e := newEnv(t, policyFile)
	e.setAnalyst(true)
	// A small audit log, written by the real hook.
	e.pre("Bash", `{"command":"ls"}`)
	e.pre("Bash", `{"command":"rm -rf /"}`)

	in := strings.Join([]string{
		rpc(1, "initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1"}}`),
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		rpc(2, "tools/list", `{}`),
		toolCall(3, "query", `{"sql":"SELECT COUNT(*) AS n FROM calls"}`),
		toolCall(4, "explain", `{"command":"rm -rf /"}`),
		toolCall(5, "draft_rule", `{"text":"version: 1\nrules:\n  - id: user.no-ls\n    verdict: deny\n    commands: [ls]\n    reason: no\n    examples:\n      match: [\"ls -la\"]\n      not_match: [\"cat x\"]\n","try":["ls"]}`),
		toolCall(6, "query", `{"sql":"DELETE FROM calls"}`),
	}, "\n") + "\n"
	stdout, stderr, err := e.runAnalyst(in)
	if err != nil {
		t.Fatalf("zaslon mcp analyst: %v\n%s", err, stderr)
	}
	byID := map[int]map[string]any{}
	sc := bufio.NewScanner(strings.NewReader(stdout))
	sc.Buffer(nil, 1<<22)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("standard output holds a line that is no JSON-RPC message: %q", sc.Text())
		}
		byID[int(m["id"].(float64))] = m
	}
	if len(byID) != 6 {
		t.Fatalf("want 6 answers, got %d:\n%s", len(byID), stdout)
	}
	text := func(id int) (string, bool) {
		res := byID[id]["result"].(map[string]any)
		return res["content"].([]any)[0].(map[string]any)["text"].(string), res["isError"].(bool)
	}
	if v := byID[1]["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Errorf("protocol version = %v", v)
	}
	listed := byID[2]["result"].(map[string]any)["tools"].([]any)
	names := make([]string, 0, len(listed))
	for _, tl := range listed {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "query,explain,draft_rule" {
		t.Errorf("tools = %v", names)
	}
	if out, isErr := text(3); isErr || !strings.Contains(out, `"rows":[[2]]`) {
		t.Errorf("query = %q (isError %v)", out, isErr)
	}
	if out, isErr := text(4); isErr || !strings.Contains(out, `"verdict":"deny"`) {
		t.Errorf("explain = %q (isError %v)", out, isErr)
	}
	out, isErr := text(5)
	switch {
	case runtime.GOOS == "windows":
		// A draft is judged under a temporary ZASLON_HOME, which Windows refuses
		// (no user ids), so the tool must answer an error and judge nothing.
		if !isErr {
			t.Errorf("draft_rule on Windows = %q, want an error", out)
		}
	case isErr || !strings.Contains(out, `"saved":false`) || !strings.Contains(out, `"ok":true`) || !strings.Contains(out, `"changed":true`):
		t.Errorf("draft_rule = %q (isError %v)", out, isErr)
	}
	if _, isErr := text(6); !isErr {
		t.Error("a DELETE must be refused")
	}
}

func TestAnalystServerIsOffByDefault(t *testing.T) {
	buildUI(t)
	e := newEnv(t, policyFile)
	for name, on := range map[string]bool{"no switch": false, "switch off": true} {
		if on {
			e.setAnalyst(false)
		}
		stdout, stderr, err := e.runAnalyst(rpc(1, "initialize", `{}`) + "\n")
		if err == nil || stdout != "" || !strings.Contains(stderr, "mcp.analyst.enabled") {
			t.Errorf("%s: err = %v, stdout = %q, stderr = %q", name, err, stdout, stderr)
		}
	}
}

func TestAnalystServerRefusesInAnAgentSession(t *testing.T) {
	buildUI(t)
	e := newEnv(t, policyFile)
	e.setAnalyst(true)
	stdout, stderr, err := e.runAnalyst(rpc(1, "initialize", `{}`)+"\n", "CLAUDECODE=1")
	if err == nil || stdout != "" || !strings.Contains(stderr, "agent session") {
		t.Errorf("err = %v, stdout = %q, stderr = %q", err, stdout, stderr)
	}
}

// TestAnalystStartIsDeniedByThePolicy asks the real hook about the commands
// that start or register the server.
func TestAnalystStartIsDeniedByThePolicy(t *testing.T) {
	e := newEnv(t, policyFile)
	for _, cmd := range []string{"zaslon mcp analyst", "claude mcp add analyst -- zaslon mcp analyst", "zaslon-ui --mcp-analyst"} {
		out := e.pre("Bash", `{"command":"`+cmd+`"}`)
		if answer(out) != "deny" {
			t.Errorf("%q: %s", cmd, out)
		}
	}
	if out := e.pre("Bash", `{"command":"zaslon mcp status"}`); answer(out) == "deny" {
		t.Errorf("zaslon mcp status was denied: %s", out)
	}
}
