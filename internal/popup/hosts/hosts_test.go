package hosts

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/conf"
)

const (
	session = "7f3a1c2e-aaaa-bbbb-cccc-0123456789ab"
	project = "/work/proj"
	guid    = "A1B2C3D4-0000-1111-2222-333344445555"
	weztern = "/opt/homebrew/bin/wezterm"
)

func defaults(t *testing.T) conf.Hosts {
	t.Helper()
	c, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.Hosts
}

func resolver(t *testing.T, env map[string]string, existing ...string) Resolver {
	t.Helper()
	return Resolver{
		Cfg:        defaults(t),
		Getenv:     func(k string) string { return env[k] },
		Executable: func(p string) bool { return contains(existing, p) },
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func open(args ...string) []string { return args }

// withLink is the resolver of a person who put "vscode_session" first for VS Code.
func withLink(t *testing.T, env map[string]string) Resolver {
	t.Helper()
	r := resolver(t, env)
	app := r.Cfg.Apps["vscode"]
	app.Actions = []string{"vscode_session", "window_app", "app"}
	r.Cfg.Apps["vscode"] = app
	return r
}

// TestEveryHostRow runs one case per row of the packaged table: how it is found, what it is
// called and the exact programs the reminder may run for it.
func TestEveryHostRow(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		existing []string
		key      string
		display  string
		kind     string
		steps    [][]string
	}{
		{
			"vscode by TERM_PROGRAM",
			map[string]string{"TERM_PROGRAM": "vscode"},
			nil, "vscode", "VS Code", "app",
			[][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode", project)},
		},
		{
			"vscode extension entrypoint",
			map[string]string{"CLAUDE_CODE_ENTRYPOINT": "claude-vscode"},
			nil, "vscode", "VS Code", "app",
			[][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode", project)},
		},
		{
			"vscode with its own bundle id",
			map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.microsoft.VSCode"},
			nil, "vscode", "VS Code", "app",
			[][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode", project)},
		},
		{
			"cursor, scheme unconfirmed",
			map[string]string{"TERM_PROGRAM": "vscode", "CLAUDE_CODE_ENTRYPOINT": "claude-vscode", "__CFBundleIdentifier": "com.todesktop.230313mzl4w4u92"},
			nil, "cursor", "Cursor", "app",
			[][]string{open("/usr/bin/open", "-b", "com.todesktop.230313mzl4w4u92", project)},
		},
		{
			"windsurf",
			map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.exafunction.windsurf"},
			nil, "windsurf", "Windsurf", "app",
			[][]string{open("/usr/bin/open", "-b", "com.exafunction.windsurf", project)},
		},
		{
			"vscode insiders",
			map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.microsoft.VSCodeInsiders"},
			nil, "vscode_insiders", "VS Code Insiders", "app",
			[][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCodeInsiders", project)},
		},
		{
			"vscodium",
			map[string]string{"CLAUDE_CODE_ENTRYPOINT": "claude-vscode", "__CFBundleIdentifier": "com.vscodium"},
			nil, "vscodium", "VSCodium", "app",
			[][]string{open("/usr/bin/open", "-b", "com.vscodium", project)},
		},
		{"iterm by session id", map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t1p2:" + guid}, nil, "iterm", "iTerm", "session", nil},
		{
			"iterm without a usable session id",
			map[string]string{"TERM_PROGRAM": "iTerm.app", "ITERM_SESSION_ID": "w0t1p2:$(id)"},
			nil, "iterm", "iTerm", "app",
			[][]string{open("/usr/bin/open", "-b", "com.googlecode.iterm2")},
		},
		{
			"wezterm with the program found",
			map[string]string{"TERM_PROGRAM": "WezTerm", "WEZTERM_PANE": "12"},
			[]string{weztern},
			"wezterm", "WezTerm", "session",
			[][]string{open(weztern, "cli", "activate-pane", "--pane-id", "12"), open("/usr/bin/open", "-b", "com.github.wez.wezterm")},
		},
		{
			"wezterm without the program",
			map[string]string{"TERM_PROGRAM": "WezTerm", "WEZTERM_PANE": "12"},
			nil, "wezterm", "WezTerm", "app",
			[][]string{open("/usr/bin/open", "-b", "com.github.wez.wezterm")},
		},
		{
			"wezterm with a hostile pane",
			map[string]string{"WEZTERM_PANE": "1; rm -rf /"},
			[]string{weztern},
			"wezterm", "WezTerm", "app",
			[][]string{open("/usr/bin/open", "-b", "com.github.wez.wezterm")},
		},
		{
			"terminal",
			map[string]string{"TERM_PROGRAM": "Apple_Terminal"},
			nil, "terminal", "Terminal", "app",
			[][]string{open("/usr/bin/open", "-b", "com.apple.Terminal")},
		},
		{
			"ghostty",
			map[string]string{"TERM_PROGRAM": "ghostty"},
			nil, "ghostty", "Ghostty", "app",
			[][]string{open("/usr/bin/open", "-b", "com.mitchellh.ghostty")},
		},
		{
			"kitty",
			map[string]string{"KITTY_WINDOW_ID": "3"},
			nil, "kitty", "kitty", "app",
			[][]string{open("/usr/bin/open", "-b", "net.kovidgoyal.kitty")},
		},
		{
			"hermes",
			map[string]string{"TERM_PROGRAM": "Hermes"},
			nil, "hermes", "Hermes", "app",
			[][]string{open("/usr/bin/open", "hermes://launch")},
		},
		{
			"claude desktop",
			map[string]string{"CLAUDE_CODE_ENTRYPOINT": "claude-desktop"},
			nil, "claude_desktop", "Claude Desktop", "app",
			[][]string{open("/usr/bin/open", "-b", "com.anthropic.claudefordesktop")},
		},
		{
			"claude desktop with a suffix",
			map[string]string{"CLAUDE_CODE_ENTRYPOINT": "claude-desktop-cowork"},
			nil, "claude_desktop", "Claude Desktop", "app",
			[][]string{open("/usr/bin/open", "-b", "com.anthropic.claudefordesktop")},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := resolver(t, tc.env, tc.existing...).Resolve(Input{SessionID: session, ProjectDir: project}, true)
			if h.Key != tc.key || h.Name != tc.display {
				t.Fatalf("host %q (%q), want %q (%q)", h.Key, h.Name, tc.key, tc.display)
			}
			if h.Open == nil || h.Open.Kind != tc.kind {
				t.Fatalf("action %+v, want kind %q", h.Open, tc.kind)
			}
			if tc.steps != nil && !reflect.DeepEqual(h.Open.Steps, tc.steps) {
				t.Errorf("steps\n got %q\nwant %q", h.Open.Steps, tc.steps)
			}
			for _, step := range h.Open.Steps {
				if !strings.HasPrefix(step[0], "/") {
					t.Errorf("program %q is not an absolute path", step[0])
				}
			}
		})
	}
}

func TestItermSelectsTheSessionByItsUniqueID(t *testing.T) {
	h := resolver(t, map[string]string{"ITERM_SESSION_ID": "w0t1p2:" + guid}).Resolve(Input{SessionID: session, ProjectDir: project}, true)
	if h.Open == nil || h.Open.Kind != "session" || len(h.Open.Steps) != 1 {
		t.Fatalf("action %+v", h.Open)
	}
	step := h.Open.Steps[0]
	if step[0] != "/usr/bin/osascript" || step[len(step)-2] != "--" || step[len(step)-1] != guid {
		t.Errorf("the id must be the last argument after --, got %q", step)
	}
	if strings.Contains(strings.Join(step[:len(step)-2], " "), guid) {
		t.Error("the id was written into the script text")
	}
}

func TestPrecedence(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"a fork beats vscode, which its terminal also claims", map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.todesktop.230313mzl4w4u92"}, "cursor"},
		{"vscode beats the iterm it was started from", map[string]string{"TERM_PROGRAM": "vscode", "ITERM_SESSION_ID": "w0t0p0:" + guid, "__CFBundleIdentifier": "com.microsoft.VSCode"}, "vscode"},
		{"an unlisted fork does not become vscode", map[string]string{"TERM_PROGRAM": "vscode", "__CFBundleIdentifier": "com.example.fork"}, ""},
		{"ties go to the key", map[string]string{"TERM_PROGRAM": "ghostty", "KITTY_WINDOW_ID": "1"}, "ghostty"},
		{"nothing known", map[string]string{"TERM_PROGRAM": "SomethingElse"}, ""},
		{"empty environment", map[string]string{}, ""},
		{"a set test needs a value", map[string]string{"WEZTERM_PANE": ""}, ""},
	}
	for _, tc := range tests {
		if got := resolver(t, tc.env).Resolve(Input{SessionID: session, ProjectDir: project}, true).Key; got != tc.want {
			t.Errorf("%s: host %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestOpenSessionOffKeepsTheNameAndDropsTheAction(t *testing.T) {
	h := resolver(t, map[string]string{"TERM_PROGRAM": "vscode"}).Resolve(Input{SessionID: session, ProjectDir: project}, false)
	if h.Name != "VS Code" || h.Open != nil {
		t.Errorf("host %+v", h)
	}
}

func TestHostileInputGivesNoExactAction(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "vscode"}
	tests := []struct {
		name string
		in   Input
		kind string
	}{
		{"valid", Input{SessionID: session, ProjectDir: project}, "session"},
		{"session with a slash", Input{SessionID: "../../x", ProjectDir: project}, "app"},
		{"session with a newline", Input{SessionID: "abc\ndef", ProjectDir: project}, "app"},
		{"session with a query", Input{SessionID: "abc&x=1", ProjectDir: project}, "app"},
		{"session with a space", Input{SessionID: "abc def", ProjectDir: project}, "app"},
		{"session starting with a hyphen", Input{SessionID: "-abc", ProjectDir: project}, "app"},
		{"session too long", Input{SessionID: strings.Repeat("a", 65), ProjectDir: project}, "app"},
		{"empty session", Input{SessionID: "", ProjectDir: project}, "app"},
		{"cwd with a newline", Input{SessionID: session, ProjectDir: "/work/proj\n--evil"}, "app"},
		{"cwd relative", Input{SessionID: session, ProjectDir: "work/proj"}, "app"},
		{"cwd with NUL", Input{SessionID: session, ProjectDir: "/work/p\x00roj"}, "app"},
		{"cwd with escape", Input{SessionID: session, ProjectDir: "/work/\x1b[2Jproj"}, "app"},
		{"cwd root", Input{SessionID: session, ProjectDir: "/"}, "app"},
		{"cwd empty", Input{SessionID: session, ProjectDir: ""}, "app"},
		{"cwd invalid utf8", Input{SessionID: session, ProjectDir: "/work/\xff"}, "app"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := withLink(t, env).Resolve(tc.in, true)
			if h.Name != "VS Code" {
				t.Fatalf("host %+v", h)
			}
			switch {
			case h.Open == nil:
				t.Fatalf("no action, want kind %q", tc.kind)
			case h.Open.Kind != tc.kind:
				t.Fatalf("kind %q, want %q", h.Open.Kind, tc.kind)
			}
			if tc.kind == "app" && !strings.HasPrefix(tc.name, "cwd") && !reflect.DeepEqual(h.Open.Steps, [][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode", project)}) {
				t.Errorf("a bad session id must still raise the project window, got %q", h.Open.Steps)
			}
			if strings.HasPrefix(tc.name, "cwd") && !reflect.DeepEqual(h.Open.Steps, [][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode")}) {
				t.Errorf("a bad cwd must never reach an argument, got %q", h.Open.Steps)
			}
			{
				for _, step := range h.Open.Steps {
					for _, arg := range step {
						if strings.ContainsAny(arg, "\n\x00\x1b") {
							t.Errorf("control character in %q", arg)
						}
					}
				}
			}
		})
	}
}

func TestCwdIsCleaned(t *testing.T) {
	got, ok := Cwd("/work/proj/../proj/./src//")
	if !ok || got != "/work/proj/src" {
		t.Errorf("got %q %v", got, ok)
	}
	// The directory is a macOS path on every build, so a drive path is no working
	// directory even where the tests run on Windows.
	for _, dir := range []string{`C:\work\proj`, "C:/work/proj", "work/proj", "/", "/.."} {
		if got, ok := Cwd(dir); ok {
			t.Errorf("Cwd(%q) = %q, want rejected", dir, got)
		}
	}
}

func TestValidators(t *testing.T) {
	t.Run("session", func(t *testing.T) {
		for in, want := range map[string]bool{session: true, "a": true, "A-b-9": true, "": false, "-a": false, "a_b": false, "a.b": false, "a b": false, "é": false, "a\n": false, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false} {
			if _, ok := SessionID(in); ok != want {
				t.Errorf("SessionID(%q) = %v", in, ok)
			}
		}
	})
	t.Run("pane", func(t *testing.T) {
		for in, want := range map[string]bool{"0": true, "123456789": true, "1234567890": false, "": false, "1a": false, "-1": false, "1\t": false, "１２": false, "1\n": false} {
			if _, ok := PaneID(in); ok != want {
				t.Errorf("PaneID(%q) = %v", in, ok)
			}
		}
	})
	t.Run("iterm", func(t *testing.T) {
		for in, want := range map[string]bool{
			"w0t0p0:" + guid: true, guid: true, "w12t3p4:" + strings.ToLower(guid): true,
			"": false, "w0t0p0:": false, "w0t0p0:" + guid + "x": false, "x:" + guid: false, "w0t0p0:" + guid + "\n": false,
			"w0t0p0:A1B2C3D4-0000-1111-2222-33334444555": false, "w0t0p0:G1B2C3D4-0000-1111-2222-333344445555": false,
			"w0t0p0:" + guid + ";id": false, "w0t0p0:$(id)": false,
		} {
			if got, ok := ItermGUID(in); ok != want || (ok && got != guid && got != strings.ToLower(guid)) {
				t.Errorf("ItermGUID(%q) = %q %v", in, got, ok)
			}
		}
	})
}

func TestEnvironmentOfTheActionIsAnAllowList(t *testing.T) {
	r := resolver(t, map[string]string{"TERM_PROGRAM": "ghostty", "HOME": "/Users/x", "SECRET_TOKEN": "s", "WEZTERM_UNIX_SOCKET": "/tmp/s", "USER": ""})
	h := r.Resolve(Input{SessionID: session, ProjectDir: project}, true)
	want := map[string]string{"HOME": "/Users/x", "WEZTERM_UNIX_SOCKET": "/tmp/s"}
	if !reflect.DeepEqual(h.Open.Env, want) || h.Open.TimeoutMS != 5000 {
		t.Errorf("env %v timeout %d", h.Open.Env, h.Open.TimeoutMS)
	}
}

func TestUserRowsCanBeAddedAndEnabled(t *testing.T) {
	user := `
[hosts.apps.cursor]
actions = ["vscode_session", "window_app", "app"]
[hosts.apps.zed]
name = "Zed"
bundle_id = "dev.zed.Zed"
match = [{ var = "TERM_PROGRAM", equals = "zed" }]
actions = ["app"]
`
	c, err := conf.Load([]byte(user))
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"__CFBundleIdentifier": "com.todesktop.230313mzl4w4u92"}
	r := Resolver{Cfg: c.Hosts, Getenv: func(k string) string { return env[k] }}
	h := r.Resolve(Input{SessionID: session, ProjectDir: project}, true)
	if h.Key != "cursor" || h.Open.Kind != "session" || h.Open.Steps[2][1] != "cursor://anthropic.claude-code/open?session="+session {
		t.Errorf("cursor with the scheme enabled: %+v", h)
	}
	env = map[string]string{"TERM_PROGRAM": "zed"}
	if h := r.Resolve(Input{ProjectDir: project}, true); h.Name != "Zed" || h.Open.Steps[0][2] != "dev.zed.Zed" {
		t.Errorf("a new row needs no code: %+v", h)
	}
}

// The link carries the raw session id of the hook input, a UUID, and nothing else. An id that is
// not a UUID, or a key derived from it, gets no link: only the window is raised.
func TestSessionLinkNeedsTheRawUUID(t *testing.T) {
	env := map[string]string{"TERM_PROGRAM": "vscode"}
	raw := "EAB9EC08-8659-4ca3-a44b-c02895b37bf2"
	h := withLink(t, env).Resolve(Input{SessionID: raw, ProjectDir: project}, true)
	if h.Open == nil || h.Open.Kind != "session" || h.Open.Steps[2][1] != "vscode://anthropic.claude-code/open?session="+raw {
		t.Fatalf("raw uuid: %+v", h.Open)
	}
	derived := "c68c531cd4cb166b47f5e2f02accdbd6" // the 32 hex digit key of the run history
	for _, id := range []string{derived, "s-1", "", raw + "x", "eab9ec08-8659-4ca3-a44b-c02895b37bf2&prompt=x", "eab9ec08865944ca3a44bc02895b37bf2"} {
		got := withLink(t, env).Resolve(Input{SessionID: id, ProjectDir: project}, true)
		if got.Open == nil || got.Open.Kind != "app" || len(got.Open.Steps) != 1 {
			t.Errorf("session %q must give no link: %+v", id, got.Open)
		}
	}
}

// VS Code gives a link to the window it knows as active, which a raised window only becomes a
// moment later. So the default reminder only raises the window and carries no link.
func TestVSCodeByDefaultOnlyRaisesTheSessionWindow(t *testing.T) {
	h := resolver(t, map[string]string{"TERM_PROGRAM": "vscode"}).Resolve(Input{SessionID: session, ProjectDir: project}, true)
	if h.Open == nil || !reflect.DeepEqual(h.Open.Steps, [][]string{open("/usr/bin/open", "-b", "com.microsoft.VSCode", project)}) {
		t.Fatalf("steps %+v", h.Open)
	}
	for _, step := range h.Open.Steps {
		for _, arg := range step {
			if strings.Contains(arg, "://") {
				t.Errorf("a link in the default action: %q", arg)
			}
		}
	}
	// The opt-in action waits between raising the window and opening the link.
	steps := withLink(t, map[string]string{"TERM_PROGRAM": "vscode"}).Resolve(Input{SessionID: session, ProjectDir: project}, true).Open.Steps
	if len(steps) != 3 || steps[1][0] != "/bin/sleep" || !strings.HasPrefix(steps[2][1], "vscode://") {
		t.Errorf("opt-in steps %q", steps)
	}
}
