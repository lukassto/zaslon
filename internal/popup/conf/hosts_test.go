package conf

import (
	"errors"
	"strings"
	"testing"
)

func TestPackagedHostsAreValidAndEveryRowHasAnAction(t *testing.T) {
	c, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Hosts.Apps) < 12 {
		t.Errorf("only %d host rows", len(c.Hosts.Apps))
	}
	for key, app := range c.Hosts.Apps {
		if len(app.Actions) == 0 || len(app.Match) == 0 || app.Name == "" {
			t.Errorf("row %s is incomplete: %+v", key, app)
		}
	}
}

func TestInvalidHostTablesFailClosed(t *testing.T) {
	app := "[hosts.apps.x]\nname = \"X\"\nmatch = [{ var = \"A\", equals = \"b\" }]\nactions = [\"app\"]\n"
	tests := map[string]struct{ user, problem string }{
		"program looked up on PATH":     {"[hosts.actions.bad]\nlabel = \"app\"\nsteps = [[\"open\", \"-b\", \"x\"]]\n", "absolute path"},
		"relative program":              {"[hosts.actions.bad]\nlabel = \"app\"\nsteps = [[\"./open\"]]\n", "absolute path"},
		"unknown placeholder":           {"[hosts.actions.bad]\nlabel = \"app\"\nsteps = [[\"/usr/bin/open\", \"{home}\"]]\n", "unknown placeholder {home}"},
		"program without candidates":    {"[hosts.actions.bad]\nlabel = \"app\"\nsteps = [[\"{program}\"]]\n", "go together"},
		"candidates without program":    {"[hosts.actions.bad]\nlabel = \"app\"\nprograms = [\"/bin/x\"]\nsteps = [[\"/usr/bin/open\"]]\n", "go together"},
		"relative candidate":            {"[hosts.actions.bad]\nlabel = \"app\"\nprograms = [\"wezterm\"]\nsteps = [[\"{program}\"]]\n", "not an absolute path"},
		"bad label":                     {"[hosts.actions.bad]\nlabel = \"window\"\nsteps = [[\"/usr/bin/open\"]]\n", "label"},
		"no steps":                      {"[hosts.actions.bad]\nlabel = \"app\"\n", "steps is empty"},
		"empty step":                    {"[hosts.actions.bad]\nlabel = \"app\"\nsteps = [[]]\n", "is empty"},
		"row with an unknown action":    {strings.Replace(app, `["app"]`, `["nope"]`, 1), `no action "nope"`},
		"row without tests":             {"[hosts.apps.x]\nname = \"X\"\nactions = [\"app\"]\n", "match is empty"},
		"test with two kinds":           {"[hosts.apps.x]\nname = \"X\"\nmatch = [{ var = \"A\", equals = \"b\", set = true }]\nactions = [\"app\"]\n", "exactly one"},
		"test with no kind":             {"[hosts.apps.x]\nname = \"X\"\nmatch = [{ var = \"A\" }]\nactions = [\"app\"]\n", "exactly one"},
		"test with a bad variable name": {"[hosts.apps.x]\nname = \"X\"\nmatch = [{ var = \"A B\", set = true }]\nactions = [\"app\"]\n", "not a variable name"},
		"row without a name":            {strings.Replace(app, `name = "X"`, `name = ""`, 1), "name"},
		"name with a newline":           {strings.Replace(app, `name = "X"`, `name = "X\nY"`, 1), "name"},
		"bad bundle id":                 {"[hosts.apps.cursor]\nbundle_id = \"x; rm\"\n", "bundle"},
		"bad scheme":                    {"[hosts.apps.cursor]\nscheme = \"Cursor://\"\n", "scheme"},
		"bad env pass name":             {"[hosts]\nenv_pass = [\"A=B\"]\n", "not a variable name"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load([]byte(tc.user))
			if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("error %v, want one that says %q", err, tc.problem)
			}
		})
	}
}

func TestAHostRowCanBeAddedWithoutCode(t *testing.T) {
	user := "[hosts.apps.zed]\nname = \"Zed\"\nbundle_id = \"dev.zed.Zed\"\nmatch = [{ var = \"TERM_PROGRAM\", equals = \"zed\" }]\nactions = [\"app\"]\n"
	c, err := Load([]byte(user))
	if err != nil {
		t.Fatal(err)
	}
	if c.Hosts.Apps["zed"].Name != "Zed" || c.Hosts.Apps["vscode"].Name != "VS Code" {
		t.Errorf("rows %v", c.Hosts.Apps)
	}
}
