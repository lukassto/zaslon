package cli

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
)

func TestConfigListGetSetPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	if code := h.run("config", "path"); code != 0 || strings.TrimSpace(h.out.String()) != h.configFile() {
		t.Errorf("path: %d %q", code, h.out)
	}
	if code := h.run("config", "set", "update.check", "true"); code != 0 {
		t.Fatalf("set: %d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Set update.check = true")
	if !strings.Contains(string(h.fs.files[h.configFile()]), "check: true") {
		t.Errorf("file = %q", h.fs.files[h.configFile()])
	}
	if code := h.run("config", "get", "update.check"); code != 0 || strings.TrimSpace(h.out.String()) != "true" {
		t.Errorf("get: %d %q", code, h.out)
	}
	h.vars["ZASLON_PRESET"] = "strict"
	h.run("config", "list")
	h.mustContain("stdout", h.out.String(), "update.check = true  [file]", "preset = strict  [env]", "hook.timeout = 2s  [default]")
	if n := strings.Count(h.out.String(), "\n"); n < 25 {
		t.Errorf("list has only %d lines", n)
	}
	h.run("config", "set", "doctor.required_tools", "Bash,Read")
	h.run("config", "get", "doctor.required_tools")
	if strings.TrimSpace(h.out.String()) != "Bash,Read" {
		t.Errorf("list value = %q", h.out)
	}
}

func TestConfigErrors(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	tests := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"config"}, 2, "usage: zaslon config"},
		{[]string{"config", "bogus"}, 2, "usage: zaslon config"},
		{[]string{"config", "get"}, 2, "usage: zaslon config"},
		{[]string{"config", "set", "preset"}, 2, "usage: zaslon config"},
		{[]string{"config", "list", "x"}, 2, "usage: zaslon config"},
		{[]string{"config", "get", "nope"}, 1, `config key "nope" does not exist`},
		{[]string{"config", "set", "nope", "1"}, 1, `config key "nope" does not exist`},
		{[]string{"config", "set", "preset", "loose"}, 1, `config key "preset": "loose" is not accepted, use strict, balanced, guardrails`},
		{[]string{"config", "set", "update.check", "maybe"}, 1, `is not true or false`},
		{[]string{"config", "set", "hook.max_input_bytes", "99999999"}, 1, "out of range"},
		{[]string{"config", "set", "update.url", "http://x"}, 1, "not accepted"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			if code := h.run(tt.args...); code != tt.code {
				t.Fatalf("exit %d, want %d", code, tt.code)
			}
			h.mustContain("stderr", h.errb.String(), tt.want)
			if h.fs.writes != 0 {
				t.Error("a rejected command wrote a file")
			}
		})
	}
	h := newHarness(t)
	h.setConfig("bogus: 1\n")
	for _, args := range [][]string{{"config", "list"}, {"config", "get", "preset"}, {"config", "set", "preset", "strict"}} {
		if code := h.run(args...); code != 1 {
			t.Errorf("%v with a broken file: exit %d", args, code)
		}
	}
	h.fs.werr = errBoom
	h.setConfig("")
	if code := h.run("config", "set", "preset", "strict"); code != 1 {
		t.Errorf("write failure: %d", code)
	}
	h.fs.werr = nil
	h.fs.files = map[string][]byte{}
	h.fs.files[h.configFile()] = []byte("preset: [x\n")
	if code := h.run("config", "set", "preset", "strict"); code != 1 {
		t.Errorf("unparseable file: %d", code)
	}
}

func TestConfigHelp(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for _, a := range []string{"-h", "--help", "help"} {
		if code := h.run("config", a); code != 0 || !strings.Contains(h.out.String(), "zaslon config get KEY") {
			t.Errorf("%s: %d", a, code)
		}
	}
}

// Every command that changes guard files refuses under an agent, whatever the
// config says.
func TestAgentRefusal(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"} {
		for _, args := range [][]string{{"config", "list"}, {"config", "set", "preset", "strict"}, {"config", "get", "preset"}, {"config", "path"}, {"trust", "/p/policy.yml"}} {
			t.Run(v+" "+strings.Join(args, " "), func(t *testing.T) {
				h := newHarness(t)
				h.vars[v] = "1"
				h.fs.files["/p/policy.yml"] = []byte("x")
				if code := h.run(args...); code != 1 {
					t.Fatalf("exit %d", code)
				}
				h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session ("+v+" is set)")
				if h.out.Len() != 0 || h.fs.writes != 0 {
					t.Errorf("the refused command did something: out %q writes %d", h.out, h.fs.writes)
				}
			})
		}
	}
}

func TestAgentRefusalSurvivesConfigEditsAndBreakage(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.vars["CLAUDECODE"] = "1"
	h.setConfig("agent:\n  env_vars: [SOMETHING_ELSE]\n")
	if code := h.run("config", "list"); code != 1 {
		t.Errorf("config that drops the names: exit %d", code)
	}
	h.setConfig("this is: [not valid")
	if code := h.run("config", "list"); code != 1 {
		t.Errorf("broken config: exit %d", code)
	}
	h2 := newHarness(t)
	h2.vars["MY_AGENT"] = "1"
	h2.setConfig("agent:\n  env_vars: [MY_AGENT]\n")
	if code := h2.run("config", "list"); code != 1 {
		t.Errorf("a configured name is ignored: exit %d", code)
	}
}

func TestTrust(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.fs.files[h.env.Platform.Cwd+"/.zaslon/policy.yml"] = []byte("rules: []\n")
	if code := h.run("trust", ".zaslon/policy.yml"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Pinned "+h.env.Platform.Cwd+"/.zaslon/policy.yml", "sha256 ")
	pins := string(h.fs.files[filepath.Join(h.root, "state", "trust.json")])
	if !strings.Contains(pins, "policy.yml") || len(pins) < 80 {
		t.Errorf("pin file = %q", pins)
	}
	if code := h.run("trust", "/missing"); code != 1 {
		t.Errorf("missing file: %d", code)
	}
	if code := h.run("trust"); code != 2 {
		t.Errorf("no path: %d", code)
	}
	h.fs.files[filepath.Join(h.root, "state", "trust.json")] = []byte("garbage")
	if code := h.run("trust", ".zaslon/policy.yml"); code != 1 {
		t.Errorf("corrupt pin file: %d", code)
	}
	h.env.StateDir = func() (string, error) { return "", errBoom }
	delete(h.vars, "ZASLON_STATE_DIR")
	if code := h.run("trust", ".zaslon/policy.yml"); code != 1 {
		t.Errorf("no state dir: %d", code)
	}
}

func TestTrustSeveralFilesPinsEachUnderItsPath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	a, b := h.env.Platform.Cwd+"/.zaslon/policy.yml", h.env.Platform.Cwd+"/sub/.zaslon/policy.yml"
	h.fs.files[a], h.fs.files[b] = []byte("rules: []\n"), []byte("rules: []\n# b\n")
	if code := h.run("trust", a, b); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Pinned "+a, "Pinned "+b)
	pins := string(h.fs.files[filepath.Join(h.root, "state", "trust.json")])
	if !strings.Contains(pins, a) || !strings.Contains(pins, b) {
		t.Errorf("pin file = %q", pins)
	}
	// One unreadable path pins nothing, not even the readable one before it.
	h2 := newHarness(t)
	h2.fs.files[a] = []byte("rules: []\n")
	if code := h2.run("trust", a, "/missing"); code != 1 {
		t.Errorf("a missing second file: exit %d", code)
	}
	if _, ok := h2.fs.files[filepath.Join(h2.root, "state", "trust.json")]; ok {
		t.Error("a failed trust left a pin behind")
	}
}

func TestAuditVerify(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	path := filepath.Join(h.root, "audit.jsonl")
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if err := log.Append(audit.Entry{Event: "pre", Tool: "Bash", Verdict: "ask", Rule: "r" + string(rune('a'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	if code := h.run("audit", "verify", "--file", path); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "entries: 3", "status: ok", "last_hash: ")
	h.mustContain("stderr", h.errb.String(), "Store the last hash somewhere the agent cannot write")

	raw := readFile(t, path)
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	lines[1] = strings.Replace(lines[1], `"rule":"rb"`, `"rule":"xx"`, 1)
	writeReal(t, path, strings.Join(lines, "\n")+"\n")
	if code := h.run("audit", "verify", "--file", path); code != 1 {
		t.Fatalf("tampered: exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "status: broken", "first_break: line 2")

	writeReal(t, path, raw+`{"v":1`)
	h.run("audit", "verify", "--file", path)
	h.mustContain("stdout", h.out.String(), "truncated:", "status: ok")
}

func TestAuditVerifyDefaultPathAndErrors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("audit", "verify"); code != 1 {
		t.Errorf("no log: %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no audit log at "+filepath.Join(h.root, "state", "audit.jsonl"))
	for _, args := range [][]string{{"audit"}, {"audit", "check"}, {"audit", "verify", "x"}, {"audit", "verify", "--bad"}} {
		if code := h.run(args...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	if code := h.run("audit", "-h"); code != 0 {
		t.Errorf("-h: %d", code)
	}
	h.vars["ZASLON_AUDIT_FILE"] = h.root // a directory cannot be read as a log
	if code := h.run("audit", "verify"); code != 1 {
		t.Errorf("unreadable log: %d", code)
	}
	h.setConfig("nope: 1\n")
	if code := h.run("audit", "verify"); code != 1 {
		t.Errorf("broken config: %d", code)
	}
	h.setConfig("")
	delete(h.vars, "ZASLON_STATE_DIR")
	delete(h.vars, "ZASLON_AUDIT_FILE")
	h.env.StateDir = func() (string, error) { return "", errBoom }
	if code := h.run("audit", "verify"); code != 1 {
		t.Errorf("no state dir: %d", code)
	}
}
