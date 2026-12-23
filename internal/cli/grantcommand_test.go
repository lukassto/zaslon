package cli

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

const (
	cmdRule    = "network.remote-copy"
	cmdSample  = "rsync -av dist/ deploy@example.com:/var/www/"
	cmdShape   = "Bash rsync -av <path> <path>"
	cmdSwitch  = "grant:\n  commands_enabled: true\n"
	cmdOnlyArg = "--command"
)

// commandHarness is a grant harness whose judge asks for cmdRule on a copy to
// a remote machine, asks under a guard rule for id_rsa and under a locked rule
// for "locked", and allows the rest. The project directory exists and the
// switch of command grants is on.
func commandHarness(t *testing.T) (*harness, string) {
	t.Helper()
	h, _ := grantHarness(t)
	project := h.env.Platform.Cwd
	h.fs.files[filepath.Join(project, "x")] = []byte("x")
	h.setConfig(cmdSwitch)
	h.judge.decide = func(c policy.Call, _ taint.State) policy.Decision {
		switch {
		case strings.Contains(c.Command, "rsync"):
			return policy.Decision{Verdict: policy.Ask, RuleID: cmdRule}
		case strings.Contains(c.Command, "id_rsa"):
			return policy.Decision{Verdict: policy.Ask, RuleID: "selfprotect.guard-files"}
		case strings.Contains(c.Command, "locked"):
			return policy.Decision{Verdict: policy.Ask, RuleID: cmdRule, Locked: true}
		case strings.Contains(c.Command, "deny"):
			return policy.Decision{Verdict: policy.Deny, RuleID: cmdRule}
		}
		return policy.Decision{Verdict: policy.Allow}
	}
	return h, project
}

func TestCommandGrantsAreOffByDefault(t *testing.T) {
	t.Parallel()
	h, _ := commandHarness(t)
	for name, setup := range map[string]func(){
		"no config":      func() { delete(h.fs.files, h.configFile()) },
		"switch false":   func() { h.setConfig("grant:\n  commands_enabled: false\n") },
		"only the shell": func() { delete(h.fs.files, h.configFile()); h.vars["ZASLON_GRANT_COMMANDS_ENABLED"] = "true" },
	} {
		setup()
		if code := h.run("grant", "add", cmdOnlyArg, cmdSample, "--for", "1h"); code != ExitFail {
			t.Errorf("%s: exit %d", name, code)
		}
		h.mustContain(name+" stderr", h.errb.String(), "command grants are off", "grant.commands_enabled", "zaslon config set")
		if _, ok := h.fs.files[h.grantsFile()]; ok {
			t.Errorf("%s: a grants file was written", name)
		}
	}
}

func TestCommandGrantAddListRevoke(t *testing.T) {
	t.Parallel()
	h, project := commandHarness(t)
	if code := h.run("grant", "add", cmdOnlyArg, cmdSample, "--for", "3h"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("preview", h.out.String(), "command", "Pattern", cmdSample, "exactly this command", "Example", "Lowers the ask of", cmdRule, "3h, until", "never covers a deny", "created", "zaslon grant revoke")
	file := string(h.fs.files[h.grantsFile()])
	h.mustContain("grants file", file, `"kind": "command"`, `"exact": true`, cmdRule, project)
	h.mustNotContain("grants file", file, `"forever"`)

	h.run("grant", "list")
	h.mustContain("list", h.out.String(), "command", project, "exact command: "+cmdSample, "relaxes: "+cmdRule)
	h.mustNotContain("list", h.out.String(), "ignored")
	id := between(t, file, `"id": "`, `"`)
	if code := h.run("grant", "revoke", id); code != ExitOK {
		t.Fatalf("revoke: exit %d %s", code, h.errb)
	}
	h.run("grant", "list")
	h.mustContain("list after revoke", h.out.String(), "no grants in force")
}

func TestCommandGrantShapeWithSample(t *testing.T) {
	t.Parallel()
	h, _ := commandHarness(t)
	if code := h.run("grant", "add", cmdOnlyArg, cmdShape, "--sample", cmdSample); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("preview", h.out.String(), "every call in this project whose shape is the pattern", "rsync -av some/path some/path", "Sample", "2h, until")
	h.mustContain("grants file", string(h.fs.files[h.grantsFile()]), `"pattern": "`+cmdShape+`"`)
	h.mustNotContain("grants file", string(h.fs.files[h.grantsFile()]), `"exact"`)
	// With --rule instead of a sample.
	if code := h.run("grant", "add", cmdOnlyArg, "Bash rsync -av <path>", "--rule", cmdRule); code != ExitOK {
		t.Fatalf("rule only: exit %d: %s", code, h.errb)
	}
}

func TestCommandGrantListSaysWhenTheSwitchIsOff(t *testing.T) {
	t.Parallel()
	h, _ := commandHarness(t)
	h.run("grant", "add", cmdOnlyArg, cmdSample)
	h.setConfig("")
	h.run("grant", "list")
	h.mustContain("list", h.out.String(), "ignored while grant.commands_enabled is off")
	h.run("doctor")
	h.mustContain("doctor", h.out.String(), "command grant(s) are ignored")
	h.setConfig(cmdSwitch)
	h.run("doctor")
	h.mustContain("doctor", h.out.String(), "Command grants are on")
}

func TestCommandGrantRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  []string
		setup func(*harness)
		want  int
		err   string
	}{
		{"agent session", []string{cmdSample}, func(h *harness) { h.vars["CLAUDECODE"] = "1" }, ExitFail, "agent"},
		{"no terminal", []string{cmdSample}, func(h *harness) { h.env.Tty = nil }, ExitFail, "terminal"},
		{"person says no", []string{cmdSample}, func(h *harness) { h.env.Tty = answers("n") }, ExitFail, "not confirmed"},
		{"shape without sample or rule", []string{cmdShape}, nil, ExitFail, "name the rule with --rule"},
		{"shape that the sample does not have", []string{"Bash rsync -av <arg>", "--sample", cmdSample}, nil, ExitFail, "does not have the shape"},
		{"sample that is not an ask", []string{"Bash ls", "--sample", "ls"}, nil, ExitFail, "only lowers an ask"},
		{"sample that is a deny", []string{"Bash deny", "--sample", "deny"}, nil, ExitFail, "only lowers an ask"},
		{"sample under a guard rule", []string{"cat id_rsa"}, nil, ExitFail, "can never lower the ask of selfprotect.guard-files"},
		{"sample under a locked rule", []string{"Bash locked", "--sample", "locked"}, nil, ExitFail, "can never lower the ask of " + cmdRule},
		{"rule of the sample differs", []string{cmdSample, "--rule", "network.upload-file"}, nil, ExitFail, "is stopped by " + cmdRule},
		{"guard rule by name", []string{"Bash ls", "--rule", "selfprotect.guard-file-write"}, nil, ExitFail, "can never lower"},
		{"secret rule by name", []string{"Bash ls", "--rule", "secrets.read-env"}, nil, ExitFail, "can never lower"},
		{"unknown rule by name", []string{"Bash ls", "--rule", "made.up-rule"}, nil, ExitFail, "can never lower"},
		{"metacharacter", []string{"Bash ls; rm x", "--rule", cmdRule}, nil, ExitFail, "holds a shell character"},
		{"variable", []string{"Bash echo $HOME", "--rule", cmdRule}, nil, ExitFail, "holds a shell character"},
		{"carrier", []string{"Bash ssh host <arg>", "--rule", cmdRule}, nil, ExitFail, "would allow any command behind it"},
		{"carrier word", []string{"Bash tool -c <arg>", "--rule", cmdRule}, nil, ExitFail, "would allow any command behind it"},
		{"not a shape", []string{"Bash 9x", "--rule", cmdRule}, nil, ExitFail, "is not a shape"},
		{"exact pipeline", []string{"rsync a b | tee x"}, nil, ExitFail, "list, a pipeline"},
		{"exact list", []string{"rsync a b; rm x"}, nil, ExitFail, "list, a pipeline"},
		{"exact redirect", []string{"rsync a b > x"}, nil, ExitFail, "has a redirect"},
		{"exact assignment", []string{"X=1 rsync a b"}, nil, ExitFail, "sets variables"},
		{"exact variable", []string{"rsync $X b"}, nil, ExitFail, "not fully known"},
		{"exact substitution", []string{"rsync $(id) b"}, nil, ExitFail, "list, a pipeline"},
		{"exact code", []string{"python3 -c 'print(1)'"}, nil, ExitFail, "passes code"},
		{"exact script path", []string{"./rsync.sh a b"}, nil, ExitFail, "path to a program"},
		{"too long a lifetime", []string{cmdSample, "--for", "100h"}, nil, ExitFail, "use --forever"},
		{"missing project", []string{cmdSample, "--project", "/nope"}, nil, ExitFail, "not an existing directory"},
		{"relative project", []string{cmdSample, "--project", "proj"}, nil, ExitFail, "absolute"},
		{"forever and for", []string{cmdSample, "--forever", "--for", "1h"}, nil, ExitUsage, "exclude each other"},
		{"path flags mixed in", []string{cmdSample, "--under", "/x"}, nil, ExitUsage, "usage"},
		{"glob mixed in", []string{cmdSample, "AGENTS.md"}, nil, ExitUsage, "usage"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := commandHarness(t)
			if tc.setup != nil {
				tc.setup(h)
			}
			args := append([]string{"grant", "add", cmdOnlyArg}, tc.args...)
			if code := h.run(args...); code != tc.want {
				t.Errorf("exit %d, want %d: %s", code, tc.want, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tc.err)
			if _, ok := h.fs.files[h.grantsFile()]; ok {
				t.Error("a grants file was written")
			}
		})
	}
}

func TestCommandGrantFlagsOfPathGrantsStayWithPathGrants(t *testing.T) {
	t.Parallel()
	h, scope := commandHarness(t)
	for _, extra := range [][]string{{"--sample", "x"}, {"--rule", cmdRule}, {"--project", scope}} {
		args := append([]string{"grant", "add", "a.md", "--under", scope}, extra...)
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", extra, code)
		}
	}
}

func TestCommandGrantForever(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tty  func(project string) func() (io.ReadCloser, error)
		want int
		err  string
	}{
		{"both answers", func(p string) func() (io.ReadCloser, error) { return answers("y", p) }, ExitOK, ""},
		{"no terminal", func(string) func() (io.ReadCloser, error) {
			return func() (io.ReadCloser, error) { return nil, io.ErrClosedPipe }
		}, ExitFail, "needs a terminal"},
		{"second answer is a word", func(string) func() (io.ReadCloser, error) { return answers("y", "forever") }, ExitFail, "not confirmed"},
		{"first answer no", func(string) func() (io.ReadCloser, error) { return answers("n") }, ExitFail, "not confirmed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, project := commandHarness(t)
			h.env.Tty = tc.tty(project)
			code := h.run("grant", "add", cmdOnlyArg, cmdSample, "--forever")
			if code != tc.want {
				t.Fatalf("exit %d, want %d: %s", code, tc.want, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tc.err)
			file, written := h.fs.files[h.grantsFile()]
			if written != (tc.want == ExitOK) {
				t.Errorf("written = %v", written)
			}
			if written {
				h.mustContain("grants file", string(file), `"forever": true`)
				h.mustNotContain("grants file", string(file), `"expires"`)
			}
		})
	}
	h, _ := commandHarness(t)
	h.env.Tty = nil
	h.stdin("y\n" + h.env.Platform.Cwd + "\n")
	if code := h.run("grant", "add", cmdOnlyArg, cmdSample, "--forever", "--yes"); code == ExitOK {
		t.Fatal("--yes or standard input skipped the questions")
	}
}
