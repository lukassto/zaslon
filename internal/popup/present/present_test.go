package present

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/bashread"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/text"
)

type fixture struct {
	t    *testing.T
	m    text.Catalog
	cfg  conf.Config
	root string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	m, err := text.LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	root = filepath.Join(root, "demo-project")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return fixture{t, m, cfg, root}
}

func (f fixture) hook(tool, input string) HookInput {
	raw := `{"hook_event_name":"PermissionRequest","session_id":"0123abcd","cwd":` + quote(f.root) + `,"tool_name":"` + tool + `","tool_input":` + input + `}`
	h, err := ParseHookInput([]byte(raw))
	if err != nil {
		f.t.Fatal(err)
	}
	return h
}

func (f fixture) build(h HookInput, opts ...func(*Presenter)) Request {
	p := NewPresenter(f.m, f.cfg, "")
	for _, o := range opts {
		o(p)
	}
	root := FindProjectRoot(h.Cwd)
	shape := bashread.NewShapeRules(f.cfg.Shape).Compute(bashread.Request{Tool: h.ToolName, Input: h.ToolInput, Cwd: h.Cwd, Root: root})
	return p.Build(h, Context{Root: root, Shape: shape})
}

func kinds(r Request) []string {
	out := make([]string, 0, len(r.Buttons))
	for _, b := range r.Buttons {
		out = append(out, b.Kind)
	}
	return out
}

func TestBashPopupShowsWhereAndWhat(t *testing.T) {
	f := newFixture(t)
	r := f.build(f.hook("Bash", `{"command":"git push origin main # reason: ship"}`))
	checks := map[string][2]string{
		"project": {r.Project, "demo-project"}, "path_full": {r.PathFull, f.root}, "tag": {r.Tag, "#0123"},
		"sentence": {r.Sentence, "Push to the remote"}, "body": {r.Body, "git push origin main"}, "strong": {r.BodyStrong, "git push"},
		"reason": {r.Reason, "“ship”"}, "label": {r.ReasonLabel, "Reason (written by the agent, not verified)"}, "branch": {r.Branch, "main"},
	}
	for name, p := range checks {
		if p[0] != p[1] {
			t.Errorf("%s = %q, want %q", name, p[0], p[1])
		}
	}
	if !r.ReasonGiven || len(r.Checks) != 0 || r.Refusal != nil {
		t.Errorf("reason given %v, checks %v, refusal %v", r.ReasonGiven, r.Checks, r.Refusal)
	}
	if got := strings.Join(kinds(r), ","); got != "deny,allow_once,allow_window,allow_project" {
		t.Fatalf("buttons = %s", got)
	}
	if r.Buttons[2].Label != "Allow git push for 1 hour" || *r.Buttons[2].Minutes != 60 || !strings.Contains(r.Buttons[2].Hint, "git push in demo-project") {
		t.Errorf("window button = %+v", r.Buttons[2])
	}
	all := r.Buttons[3]
	if all.Label != "Allow everything in demo-project for 1 hour" || all.Sublabel != "any command or file, for 1 hour" || !strings.Contains(all.Hint, "any tool") || len(all.Keys) != 0 {
		t.Errorf("project button = %+v", all)
	}
}

func TestKeysFollowReturnAnswer(t *testing.T) {
	f := newFixture(t)
	h := f.hook("Bash", `{"command":"git push"}`)
	deny := f.build(h)
	if deny.Buttons[0].Keys[0] != "esc" || deny.Buttons[1].Keys[0] != "cmd-return" || deny.Buttons[2].Keys[0] != "opt-1" {
		t.Errorf("default keys: %+v", deny.Buttons)
	}
	f.cfg.Popup.ReturnAnswer = "deny"
	if d := f.build(h); d.Buttons[0].Keys[0] != "esc" || d.Buttons[1].Keys[0] != "cmd-return" {
		t.Errorf("deny keys: %+v", d.Buttons)
	}
	f.cfg.Popup.ReturnAnswer = "once"
	once := f.build(h)
	if once.Buttons[1].Keys[0] != "return" {
		t.Errorf("once keys: %+v", once.Buttons[1])
	}
}

func TestCompoundCommandGetsOnlyAllowOnce(t *testing.T) {
	f := newFixture(t)
	r := f.build(f.hook("Bash", `{"command":"ls | wc -l"}`))
	if got := strings.Join(kinds(r), ","); got != "deny,allow_once,allow_project" {
		t.Errorf("buttons = %s", got)
	}
	if !strings.HasPrefix(r.Sentence, "Several steps") || r.Refusal == nil || !strings.Contains(*r.Refusal, "No time permission for a kind") {
		t.Errorf("sentence %q refusal %v", r.Sentence, r.Refusal)
	}
}

func TestLongCommandKeepsHeadAndTail(t *testing.T) {
	f := newFixture(t)
	r := f.build(f.hook("Bash", `{"command":"echo `+strings.Repeat("a", 6000)+` && rm -rf /tail-marker"}`))
	if !strings.Contains(r.Body, "characters cut from the middle") || !strings.HasSuffix(r.Body, "rm -rf /tail-marker") || !strings.HasPrefix(r.Body, "echo aaa") {
		t.Errorf("body = %.60q ... %.40q", r.Body, r.Body[len(r.Body)-40:])
	}
}

func TestHostileCharactersAreVisibleAndChecked(t *testing.T) {
	f := newFixture(t)
	h := f.hook("Bash", `{"command":"ls \u202egnp.exe\u202c\u001b[2Jа"}`)
	h.SessionID = "ab\u202ecd"
	r := f.build(h)
	all := r.Body + r.Tag + r.Sentence
	if strings.ContainsRune(all, 0x202e) || strings.ContainsRune(all, 0x1b) || !strings.Contains(r.Body, "<U+202E>") {
		t.Errorf("hidden characters survived: %q", r.Body)
	}
	if len(r.Checks) != 2 || r.Checks[0] != f.m.T("check_characters") || r.Checks[1] != f.m.T("check_control") {
		t.Errorf("checks = %v", r.Checks)
	}
}

func TestOutsidePathsAreNamedAndIgnoredOnes_are_not(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the popup runs on macOS: the cases use POSIX paths")
	}
	f := newFixture(t)
	r := f.build(f.hook("Bash", `{"command":"cat /etc/hosts > /dev/null; ls `+f.root+`/src ~/x"}`))
	if len(r.Checks) != 1 || !strings.Contains(r.Checks[0], "/etc/hosts") || strings.Contains(r.Checks[0], "/dev/null") || strings.Contains(r.Checks[0], f.root) {
		t.Errorf("checks = %v", r.Checks)
	}
	with := f.build(f.hook("Bash", `{"command":"ls ~/x"}`), func(p *Presenter) { p.home = "/Users/someone" })
	if len(with.Checks) != 1 || !strings.Contains(with.Checks[0], "~/x") {
		t.Errorf("home path checks = %v", with.Checks)
	}
}

func TestReasonRules(t *testing.T) {
	f := newFixture(t)
	none := f.build(f.hook("Bash", `{"command":"ls"}`))
	if none.ReasonGiven || none.Reason != "No reason given" {
		t.Errorf("none = %+v", none)
	}
	quoted := f.build(f.hook("Bash", `{"command":"echo \"x # reason: not a comment\""}`))
	if quoted.ReasonGiven || !strings.Contains(quoted.Body, "# reason: not a comment") {
		t.Errorf("quoted text was cut: %+v", quoted)
	}
	long := f.build(f.hook("Bash", `{"command":"ls # reason: `+strings.Repeat("x", 400)+`"}`))
	if n := len([]rune(long.Reason)); n != f.cfg.Display.ReasonMaxChars+2 {
		t.Errorf("reason length %d", n)
	}
}

func TestMCPAndOtherTools(t *testing.T) {
	f := newFixture(t)
	h := f.hook("mcp__gh__get", `{"x":"y"}`)
	h.MCPServer = &MCPServer{Name: "gh"}
	if r := f.build(h); r.Sentence != "Call mcp__gh__get on gh" {
		t.Errorf("mcp sentence %q", r.Sentence)
	}
	r := f.build(f.hook("WebFetch", `{}`))
	if r.Sentence != "Use the tool WebFetch" || strings.Join(kinds(r), ",") != "deny,allow_once,allow_project" {
		t.Errorf("other = %q %v", r.Sentence, kinds(r))
	}
	if !strings.Contains(f.build(f.hook("WebFetch", `{"b":1,"a":"é"}`)).Body, "{\n  \"b\": 1,\n  \"a\": \"é\"\n}") {
		t.Error("tool input is not shown as ordered, indented JSON")
	}
}

func TestFileToolSentences(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the popup runs on macOS: the cases use POSIX paths")
	}
	f := newFixture(t)
	h := f.hook("Write", `{"file_path":"src/a.py","content":"x"}`)
	if got := f.build(h).Sentence; got != "Create src/a.py" {
		t.Errorf("create = %q", got)
	}
	if err := os.MkdirAll(filepath.Join(f.root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(f.root, "src", "a.py"), []byte("x"), 0o644)
	if got := f.build(h).Sentence; got != "Edit src/a.py" {
		t.Errorf("edit = %q", got)
	}
	if got := f.build(f.hook("Edit", `{}`)).Sentence; !strings.Contains(got, "path not given") {
		t.Errorf("no path = %q", got)
	}
	btn := f.build(h).Buttons[2]
	if !strings.Contains(btn.Label, "Write in this folder") {
		t.Errorf("file tool button = %q", btn.Label)
	}
}

func TestHomeIsShortenedAndLongPathsLoseTheirMiddle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the popup runs on macOS: the cases use POSIX paths")
	}
	f := newFixture(t)
	home, _ := filepath.EvalSymlinks(t.TempDir())
	deep := filepath.Join(home, strings.Repeat("a", 40), strings.Repeat("b", 40), "proj")
	if err := os.MkdirAll(filepath.Join(deep, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := f.hook("Bash", `{"command":"ls"}`)
	h.Cwd = deep
	r := f.build(h, func(p *Presenter) { p.home = home })
	shown := r.PathParent + r.PathName
	if !strings.HasPrefix(shown, "~/aaaa") || !strings.Contains(shown, "...") || r.PathName != "proj" || !strings.HasSuffix(r.PathParent, "/") || len([]rune(shown)) > f.cfg.Display.PathMaxChars || r.PathFull != deep {
		t.Errorf("shown %q parent %q name %q", shown, r.PathParent, r.PathName)
	}
}

func (f fixture) buildFor(h HookInput, host hosts.Host, tweak func(*conf.Config)) Request {
	cfg := f.cfg
	if tweak != nil {
		tweak(&cfg)
	}
	root := FindProjectRoot(h.Cwd)
	return NewPresenter(f.m, cfg, "").Build(h, Context{Root: root, Host: host})
}

func TestReminderTitleNamesTheHost(t *testing.T) {
	f := newFixture(t)
	h := f.hook("Bash", `{"command":"ls"}`)
	if got := f.buildFor(h, hosts.Host{Name: "VS Code"}, nil).ReminderTitle; got != "Waiting in VS Code" {
		t.Errorf("title %q", got)
	}
	if got := f.buildFor(h, hosts.Host{}, nil).ReminderTitle; got != "Waiting in Claude Code" {
		t.Errorf("title %q", got)
	}
}

func TestFooterSentencesNameTheHostAndTheWait(t *testing.T) {
	f := newFixture(t)
	h := f.hook("Bash", `{"command":"ls"}`)
	tests := []struct {
		name           string
		host           hosts.Host
		wait           int
		timeout, fixed string
	}{
		{"known host", hosts.Host{Name: "VS Code"}, 300, "No answer in {time}: Claude Code also asks in VS Code.", "No answer in 5 min: Claude Code also asks in VS Code."},
		{"unknown host", hosts.Host{}, 300, "No answer in {time}: Claude Code also asks in the terminal.", "No answer in 5 min: Claude Code also asks in the terminal."},
		{"seconds", hosts.Host{Name: "Cursor"}, 90, "No answer in {time}: Claude Code also asks in Cursor.", "No answer in 90 s: Claude Code also asks in Cursor."},
		{"one minute", hosts.Host{Name: "Ghostty"}, 60, "No answer in {time}: Claude Code also asks in Ghostty.", "No answer in 1 min: Claude Code also asks in Ghostty."},
	}
	for _, tc := range tests {
		r := f.buildFor(h, tc.host, func(c *conf.Config) { c.Popup.WaitSeconds = tc.wait })
		if r.FooterTimeout != tc.timeout || r.FooterFixed != tc.fixed || r.Countdown != "always" || r.Chip != "Needs you" {
			t.Errorf("%s: %q %q %q chip %q", tc.name, r.FooterTimeout, r.FooterFixed, r.Countdown, r.Chip)
		}
	}
	if r := f.buildFor(h, hosts.Host{}, func(c *conf.Config) { c.Popup.Countdown = conf.CountdownLast }); r.Countdown != "last" {
		t.Errorf("countdown %q", r.Countdown)
	}
}

func TestReminderTextAndButtons(t *testing.T) {
	f := newFixture(t)
	h := f.hook("Bash", `{"command":"ls"}`)
	steps := [][]string{{"/usr/bin/open", "-b", "x"}}
	session := hosts.Host{Name: "VS Code", Open: &hosts.Open{Kind: conf.LabelSession, Steps: steps}}
	app := hosts.Host{Name: "Ghostty", Open: &hosts.Open{Kind: conf.LabelApp, Steps: steps}}
	tests := []struct {
		name                   string
		host                   hosts.Host
		limit                  int
		text, closeLabel, open string
		closeKeys, openKeys    string
	}{
		{"exact session, no limit", session, 0, "Claude Code asks there now. This window closes when it moves on.", "Close", "Open session", "esc", "cmd-return"},
		{"app only", app, 0, "Claude Code asks there now. This window closes when it moves on.", "Close", "Open Ghostty", "esc", "cmd-return"},
		{"unknown host", hosts.Host{}, 0, "Claude Code asks there now. This window closes when it moves on.", "OK", "", "return esc", ""},
		{"known host without an action", hosts.Host{Name: "Hermes"}, 0, "Claude Code asks there now. This window closes when it moves on.", "OK", "", "return esc", ""},
		{"with a time limit", session, 10, "Claude Code asks there now. This window closes when it moves on, or after 10 min.", "Close", "Open session", "esc", "cmd-return"},
	}
	for _, tc := range tests {
		r := f.buildFor(h, tc.host, func(c *conf.Config) { c.Popup.ReminderMaxMinutes = tc.limit })
		if r.ReminderText != tc.text || r.CloseLabel != tc.closeLabel || r.OpenLabel != tc.open || strings.Join(r.CloseKeys, " ") != tc.closeKeys || strings.Join(r.OpenKeys, " ") != tc.openKeys {
			t.Errorf("%s: %+v", tc.name, r)
		}
		if (r.Open != nil) != (tc.open != "") {
			t.Errorf("%s: action %+v", tc.name, r.Open)
		}
	}
	if r := f.buildFor(h, session, func(c *conf.Config) { c.Popup.Reminder = false }); r.Reminder {
		t.Error("the reminder flag is not passed on")
	}
}

func TestLearnRow(t *testing.T) {
	f := newFixture(t)
	p := NewPresenter(f.m, f.cfg, "")
	row := p.LearnRow(guard.Suggestion{ID: "abcd1234", Shape: "git push", Project: "/p", Runs: 3, DistinctDays: 3, SuggestedLifetimeSeconds: 14 * 86400})
	if row.Text != "You allowed git push here 3 times on 3 days. Remember it for 14 days?" || row.Where != "In /p" || !strings.Contains(row.Errors["factor_required"], "abcd1234") {
		t.Errorf("row = %+v", row)
	}
	req := p.Build(f.hook("Bash", `{"command":"git push"}`), Context{Root: f.root, Learn: &guard.Suggestion{ID: "abcd1234", Shape: "x", Project: "/p", Runs: 1, DistinctDays: 1, SuggestedLifetimeSeconds: 3600}})
	if req.Learn == nil {
		t.Error("the row is missing in the request")
	}
}

func TestParseHookInputRejectsOtherEvents(t *testing.T) {
	for _, bad := range []string{`{"hook_event_name":"PreToolUse","tool_name":"Bash"}`, `{"hook_event_name":"PermissionRequest"}`, `[`, `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":[1]}`} {
		if _, err := ParseHookInput([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	h, err := ParseHookInput([]byte(`{"hook_event_name":"PermissionRequest","tool_name":"Bash","agent_id":"a1","unknown":1}`))
	if err != nil || !h.IsSubagent() {
		t.Errorf("subagent: %v %v", h, err)
	}
}

func TestDisplayPathAndBranch(t *testing.T) {
	if got := DisplayPath("/Users/x/p", "/Users/x", "~", 72, "..."); got != "~/p" {
		t.Errorf("home = %q", got)
	}
	if got := DisplayPath("/"+strings.Repeat("a", 100), "/", "~", 20, "..."); len([]rune(got)) > 20 {
		t.Errorf("long = %q", got)
	}
	dir := t.TempDir()
	if GitBranch(dir) != "" {
		t.Error("branch without a repository")
	}
	_ = os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("0123456789abcdef\n"), 0o644)
	if GitBranch(dir) != "" {
		t.Error("detached head gave a branch")
	}
}
