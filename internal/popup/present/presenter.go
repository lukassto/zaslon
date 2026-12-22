package present

import (
	"cmp"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/popup/bashread"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/text"
)

// pathWord finds folder-like words: a "/" or "~" at the start of a word.
var pathWord = regexp.MustCompile(`(?:^|[\s='"(])((?:~|/)[^\s'"();|&<>` + "`" + `$]*)`)

var refusalKey = map[bashread.Refusal]string{ //nolint:gochecknoglobals // read-only table, never modified
	bashread.RefuseNoProj: "refusal_no_project", bashread.RefuseTool: "refusal_tool",
	bashread.RefuseCompound: "refusal_compound", bashread.RefuseEnv: "refusal_env",
	bashread.RefuseParse: "refusal_parse", bashread.RefuseProgram: "refusal_program",
	bashread.RefuseArgs: "refusal_args", bashread.RefusePath: "refusal_path",
	bashread.RefuseEmpty: "refusal_empty",
}

// Presenter builds the dialog request.
type Presenter struct {
	m         text.Catalog
	cfg       conf.Config
	home      string
	headliner *bashread.Headliner
	ignore    map[string]bool
	reviewer  Reviewer
}

// NewPresenter wires a presenter. home is the user's home folder.
func NewPresenter(m text.Catalog, cfg conf.Config, home string) *Presenter {
	ign := map[string]bool{}
	for _, p := range cfg.Display.IgnorePaths {
		ign[p] = true
	}
	return &Presenter{m: m, cfg: cfg, home: home, ignore: ign, headliner: bashread.NewHeadliner(m, cfg.Shape, cfg.Headline)}
}

// Context is what Build needs besides the hook input.
type Context struct {
	Root string
	// SessionRoot is the folder of the Claude Code session, "" when unknown. The header shows it
	// in place of the call's own folder, which stays in the full path.
	SessionRoot string
	Shape       bashread.ShapeResult
	Windows     []OpenWindow
	Learn       *guard.Suggestion
	// Host is the app that runs Claude Code; the zero value means it is unknown.
	Host hosts.Host
}

func line(s string) string { return text.Neutralise(s) }

func (p *Presenter) sentence(h HookInput, shape bashread.ShapeResult) string {
	m, name := p.m, line(h.ToolName)
	if h.ToolName == p.cfg.Shape.BashTool {
		command, ok := h.ToolInput["command"].(string)
		if !ok {
			return m.T("sentence_bash_empty")
		}
		return p.headliner.Headline(command, shape.Refusal == bashread.RefuseCompound)
	}
	if field, ok := p.cfg.Shape.PathTools[h.ToolName]; ok {
		return p.fileSentence(h, field)
	}
	if h.MCPServer != nil || strings.HasPrefix(h.ToolName, p.cfg.Shape.MCPPrefix) {
		server := m.T("unknown_value")
		if h.MCPServer != nil {
			server = h.MCPServer.Name
		}
		return m.T("sentence_mcp", "tool", name, "server", line(server))
	}
	return m.T("sentence_other", "tool", name)
}

func (p *Presenter) fileSentence(h HookInput, field string) string {
	target, ok := h.ToolInput[field].(string)
	if !ok {
		return p.m.T("sentence_path_unknown")
	}
	key := "sentence_file_edit"
	if slices.Contains(p.cfg.Shape.CreateTools, h.ToolName) && !exists(target, h.Cwd) {
		key = "sentence_file_create"
	}
	return p.m.T(key, "path", line(target))
}

func exists(target, cwd string) bool {
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	_, err := os.Stat(target)
	return err == nil || !os.IsNotExist(err)
}

func (p *Presenter) tag(h HookInput) string {
	r := []rune(h.SessionID)
	short := string(r[:min(p.cfg.Display.SessionIDChars, len(r))])
	if short == "" {
		return ""
	}
	return p.m.T("tag_session", "id", line(short))
}

// folder returns the dimmed parents, the last folder and the full path.
func (p *Presenter) folder(h HookInput, root, sessionRoot string) (parent, name, full string) {
	dir := h.Cwd
	if sessionRoot != "" {
		dir = sessionRoot
	} else if dir == "" {
		dir = root
	}
	if dir == "" {
		unknown := p.m.T("unknown_project")
		return "", unknown, unknown
	}
	safe := line(dir)
	short := DisplayPath(safe, line(p.home), p.m.T("home_marker"), p.cfg.Display.PathMaxChars, p.m.T("path_cut_marker"))
	cut := strings.LastIndex(short, "/") + 1
	if sessionRoot != "" && h.Cwd != "" && line(h.Cwd) != safe {
		// The call runs elsewhere (a worktree, a scratch folder): the tooltip says so.
		safe += "\n" + p.m.T("path_call_in", "path", line(h.Cwd))
	}
	return short[:cut], short[cut:], safe
}

// body returns the display text and the raw text it came from. shown is a
// Bash command without its reason comments; nil for other tools, whose input
// is shown as JSON.
func (p *Presenter) body(h HookInput, shown *string) (display, raw string) {
	raw = IndentJSON(h.RawInput)
	if shown != nil {
		raw = *shown
	}
	d := p.cfg.Display
	cut := text.CutMiddle(raw, d.TruncateAboveChars, d.HeadChars, d.TailChars)
	if !cut.WasCut() {
		return text.NeutraliseBlock(raw), raw
	}
	marker := p.m.T("cut_marker", "omitted", strconv.Itoa(cut.Omitted))
	return strings.Join([]string{text.NeutraliseBlock(cut.Head), marker, text.NeutraliseBlock(cut.Tail)}, "\n"), raw
}

func (p *Presenter) outsidePaths(raw, root string) []string {
	if root == "" {
		return nil
	}
	var found []string
	for _, match := range pathWord.FindAllStringSubmatch(raw, -1) {
		word := match[1]
		full, ok := p.expandHome(word)
		if !ok {
			continue
		}
		full = path.Clean(full)
		if bashread.Inside(full, root) || p.ignore[full] || slices.Contains(found, word) {
			continue
		}
		found = append(found, word)
	}
	found = found[:min(len(found), p.cfg.Display.MaxOutsidePaths)]
	for i, w := range found {
		found[i] = line(w)
	}
	return found
}

// expandHome turns a leading "~" into the home directory. It reports false for
// a word that cannot be checked: "~user", or "~" without a known home.
func (p *Presenter) expandHome(word string) (string, bool) {
	switch {
	case word == "~" || strings.HasPrefix(word, "~/"):
		if p.home == "" {
			return "", false
		}
		return p.home + word[1:], true
	case strings.HasPrefix(word, "~"):
		return "", false
	}
	return word, true
}

// checks returns the check lines. Paths outside the project are looked for in
// raw (what runs), odd characters in whole (the input with the agent's reason).
func (p *Presenter) checks(raw, whole string, isBash bool, root string) []string {
	checks := []string{}
	if isBash {
		if outside := p.outsidePaths(raw, root); len(outside) > 0 {
			checks = append(checks, p.m.T("check_outside", "paths", strings.Join(outside, p.m.T("outside_separator"))))
		}
	}
	if text.CountNonASCII(whole) > 0 {
		checks = append(checks, p.m.T("check_characters"))
	}
	if text.NeutraliseBlock(whole) != whole {
		checks = append(checks, p.m.T("check_control"))
	}
	return checks
}

func (p *Presenter) windowsLine(ws []OpenWindow) *string {
	if len(ws) == 0 {
		return nil
	}
	rows := make([]string, 0, len(ws))
	for _, w := range ws {
		minutes := strconv.Itoa(w.MinutesLeft)
		if w.Project {
			rows = append(rows, p.m.T("line_window_project", "minutes", minutes))
			continue
		}
		rows = append(rows, p.m.T("line_window", "tool", line(w.Tool), "shape", line(w.Shape), "minutes", minutes))
	}
	s := p.m.T("line_windows", "rows", strings.Join(rows, p.m.T("rows_separator")))
	return &s
}

// Build makes the dialog request for one hook input.
func (p *Presenter) Build(h HookInput, c Context) Request {
	m := p.m
	command, isStr := h.ToolInput["command"].(string)
	isBash := h.ToolName == p.cfg.Shape.BashTool && isStr
	var shown *string
	var reason string
	var reasonGiven bool
	if isBash {
		s, r, ok := bashread.SplitReason(command)
		shown, reason, reasonGiven = &s, r, ok
	}
	display, raw := p.body(h, shown)
	parent, name, full := p.folder(h, c.Root, c.SessionRoot)
	whole := raw
	if isStr {
		whole = command
	}
	req := Request{
		Brand: m.T("brand"), Chip: m.T("chip"), Tag: p.tag(h),
		Project: m.T("unknown_project"), PathParent: parent, PathName: name, PathFull: full,
		Ellipsis: m.T("path_cut_marker"), Sentence: p.sentence(h, c.Shape),
		Checks: p.checks(raw, whole, isBash, c.Root), Body: display, MoreLines: m.T("more_lines"), MoreLine: m.T("more_line"),
		ReasonLabel: m.T("reason_label"), Reason: p.reasonText(reason, reasonGiven), ReasonGiven: reasonGiven,
		WindowsLine: p.windowsLine(c.Windows), Buttons: p.buttons(h, c.Root, c.Shape),
		FooterClick: m.T("footer_click_first"), Countdown: p.cfg.Popup.Countdown, Reminder: p.cfg.Popup.Reminder,
		ReminderTitle: p.reminderTitle(c.Host), ReminderText: p.reminderText(),
	}
	p.footer(&req, c.Host)
	p.reminderButtons(&req, c.Host)
	if shownRoot := cmp.Or(c.SessionRoot, c.Root); shownRoot != "" {
		req.Project, req.Branch = line(ProjectName(shownRoot)), line(GitBranch(shownRoot))
	}
	if shown != nil {
		req.BodyStrong = p.headliner.Lead(*shown)
		req.Review = p.review(*shown, display)
	}
	if k, ok := refusalKey[c.Shape.Refusal]; ok {
		s := m.T(k)
		req.Refusal = &s
	}
	if c.Learn != nil {
		row := p.LearnRow(*c.Learn)
		req.Learn = &row
	}
	return req
}

func (p *Presenter) reasonText(reason string, given bool) string {
	if !given {
		return p.m.T("reason_none")
	}
	r := []rune(reason)
	return p.m.T("reason_quote", "text", line(string(r[:min(len(r), p.cfg.Display.ReasonMaxChars)])))
}

func (p *Presenter) reminderTitle(h hosts.Host) string {
	if h.Name == "" {
		return p.m.T("reminder_title_unknown")
	}
	return p.m.T("reminder_title", "host", line(h.Name))
}

// footer fills the footer sentence. The template keeps {time} for the window, which
// counts down live; the fixed sentence names the whole wait.
func (p *Presenter) footer(req *Request, h hosts.Host) {
	name := p.m.T("host_unknown")
	if h.Name != "" {
		name = line(h.Name)
	}
	req.FooterTimeout = p.m.T("footer_timeout", "host", name)
	req.FooterFixed = p.m.T("footer_timeout", "host", name, "time", p.m.Wait(p.cfg.Popup.WaitSeconds))
}

func (p *Presenter) reminderText() string {
	if p.cfg.Popup.ReminderMaxMinutes > 0 {
		return p.m.T("reminder_text_limited", "minutes", strconv.Itoa(p.cfg.Popup.ReminderMaxMinutes))
	}
	return p.m.T("reminder_text")
}

// reminderButtons decides the reminder's buttons. With an action prepared by the hook:
// Close (Esc) and the primary button (Cmd-Return). Without: one OK for Return and Esc.
func (p *Presenter) reminderButtons(req *Request, h hosts.Host) {
	m := p.m
	if h.Open == nil {
		req.CloseLabel, req.CloseKeys = m.T("ok_label"), []string{m.T("key_return"), m.T("key_esc")}
		return
	}
	req.CloseLabel, req.CloseKeys = m.T("close_label"), []string{m.T("key_esc")}
	req.OpenKeys, req.Open = []string{m.T("key_cmd_return")}, h.Open
	if h.Open.Kind == conf.LabelSession {
		req.OpenLabel, req.OpenHint = m.T("open_session_label"), m.T("hint_open_session")
		return
	}
	req.OpenLabel, req.OpenHint = m.T("open_app_label", "app", line(h.Name)), m.T("hint_open_app", "app", line(h.Name))
}

func itoa(n int) string { return strconv.Itoa(n) }
