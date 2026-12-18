package present

import (
	"strings"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/popup/bashread"
	"github.com/lukassto/zaslon/internal/popup/guard"
)

// keys returns the key caps for an answer. Return shows on Allow once only when
// popup.return_answer is "once"; with "none" it answers nothing and with "deny"
// it stays off the narrow Deny button. Deny prints only Esc: it is the key that
// always denies, and the button is narrow.
func (p *Presenter) keys(kind string) []string {
	m, once := p.m, p.cfg.Popup.ReturnAnswer == "once"
	switch kind {
	case KindDeny:
		return []string{m.T("key_esc")}
	case KindAllowOnce:
		if once {
			return []string{m.T("key_return")}
		}
		return []string{m.T("key_cmd_return")}
	case KindAllowWindow:
		return []string{m.T("key_option_1")}
	}
	return []string{}
}

// shapeName gives the words for the button: the command kind, the tool, or a
// folder-wide file tool.
func (p *Presenter) shapeName(tool, shape string) string {
	name := tool
	if tool == p.cfg.Shape.BashTool {
		name = shape
	} else if _, ok := p.cfg.Shape.PathTools[tool]; ok {
		name = p.m.T("shape_name_file", "tool", tool)
	}
	limit, marker := p.cfg.Display.ShapeLabelChars, p.m.T("path_cut_marker")
	if r := []rune(name); len(r) > limit {
		name = string(r[:limit-utf8.RuneCountInString(marker)]) + marker
	}
	return line(name)
}

func (p *Presenter) buttons(h HookInput, root string, shape bashread.ShapeResult) []Button {
	m := p.m
	project := ""
	if root != "" {
		project = line(ProjectName(root))
	}
	out := []Button{
		{Label: m.T("button_deny"), Kind: KindDeny, Hint: m.T("hint_deny"), Keys: p.keys(KindDeny)},
		{Label: m.T("button_once"), Kind: KindAllowOnce, Hint: m.T("hint_once"), Keys: p.keys(KindAllowOnce)},
	}
	if shape.Defined() {
		for _, minutes := range p.cfg.Windows.OptionsMinutes {
			minutes := minutes
			duration := p.m.Duration(minutes)
			out = append(out, Button{
				Label: m.T("button_kind", "kind", p.shapeName(h.ToolName, shape.Shape), "duration", duration),
				Kind:  KindAllowWindow, Minutes: &minutes, Keys: p.keys(KindAllowWindow),
				Hint: m.T("hint_kind", "tool", line(h.ToolName), "shape", line(shape.Shape), "project", project, "duration", duration),
			})
		}
	}
	if root != "" {
		minutes := p.cfg.Windows.ProjectMinutes
		duration := m.Duration(minutes)
		out = append(out, Button{
			Label: m.T("button_all", "project", project, "duration", duration), Sublabel: m.T("button_all_sub", "duration", duration),
			Kind: KindAllowProject, Minutes: &minutes, Keys: p.keys(KindAllowProject), Hint: m.T("hint_all", "project", project, "duration", duration),
		})
	}
	return out
}

// LearnRow returns the suggestion row: shape, project, days and lifetime in
// the text or the tooltip.
func (p *Presenter) LearnRow(s guard.Suggestion) LearnRow {
	m := p.m
	shape, project := line(s.Shape), line(s.Project)
	lifetime := m.Lifetime(s.SuggestedLifetimeSeconds)
	errs := make(map[string]string, len(m.LearnErrors))
	for k, v := range m.LearnErrors {
		errs[k] = strings.ReplaceAll(v, "{id}", s.ID)
	}
	return LearnRow{
		ID: s.ID, Where: m.T("learn_where", "project", project), WhereFull: project,
		Text:     m.T("learn_text", "shape", shape, "runs", itoa(s.Runs), "days", itoa(s.DistinctDays), "lifetime", lifetime),
		Remember: m.T("learn_remember"), Dismiss: m.T("learn_dismiss"),
		HintRemember: m.T("learn_hint_remember", "shape", shape, "project", project, "lifetime", lifetime),
		HintDismiss:  m.T("learn_hint_dismiss"), DismissedNote: m.T("learn_dismissed_note"),
		ErrorNote: m.T("learn_error"), DismissErrorNote: m.T("learn_dismiss_error"), Errors: errs,
	}
}
