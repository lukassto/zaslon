package cli

import (
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/banner"
	"github.com/lukassto/zaslon/internal/steps"
	"github.com/lukassto/zaslon/internal/version"
)

// Step ids of the setup commands, worded by setupStepKeys.
const (
	stepBackup      = "backup"
	stepHooksAdd    = "hooks_add"
	stepHooksRemove = "hooks_remove"
	stepSkill       = "skill"
)

// stepScreen says what the output is, with the same test as the banner and
// `zaslon update`: not a terminal, NO_COLOR and TERM=dumb all give plain lines.
func (c shared) stepScreen() steps.Screen {
	return steps.Screen{Rich: banner.DetectMode(c.Getenv, c.Platform.StdoutTTY) != banner.None, Sleep: c.Sleep}
}

// stepKeys are the catalogue keys of one step: its name, its name when done
// and the text beside it while it runs.
type stepKeys struct{ label, done, running string }

func setupStepKeys(id string) stepKeys {
	switch id {
	case stepBackup:
		return stepKeys{"cli.setup.backup", "cli.setup.backup_done", "cli.setup.backup_running"}
	case stepHooksAdd:
		return stepKeys{"cli.setup.hooks_add", "cli.setup.hooks_add_done", "cli.setup.hooks_add_running"}
	case stepHooksRemove:
		return stepKeys{"cli.setup.hooks_remove", "cli.setup.hooks_remove_done", "cli.setup.hooks_remove_running"}
	case stepSkill:
		return stepKeys{"cli.setup.skill", "cli.setup.skill_done", "cli.setup.skill_running"}
	}
	return stepKeys{}
}

// stepSpec words a step with the catalogue.
func (c shared) stepSpec(id string) steps.Step {
	k, t := setupStepKeys(id), c.Msg.Text
	return steps.Step{ID: id, Label: t(k.label), DoneLabel: t(k.done), Running: t(k.running)}
}

// stepView shows the steps of a setup command with the look of internal/steps.
func (c shared) stepView(ids ...string) (*steps.View, error) {
	look, err := steps.DefaultConfig()
	if err != nil {
		return nil, err
	}
	list := make([]steps.Step, 0, len(ids))
	for _, id := range ids {
		list = append(list, c.stepSpec(id))
	}
	opts := steps.Options{Skipped: c.Msg.Text("cli.setup.skipped")}
	return steps.New(c.Out, look, clock{now: c.Now}, c.stepScreen(), opts, list), nil
}

// showHeader prints the Z mark with the title of the command and, beside it,
// the scope and the file the command works on.
func (c shared) showHeader(sv *steps.View, cmd, scope, path string) {
	title := c.Msg.Text(map[string]string{"init": "cli.setup.header_init", "uninstall": "cli.setup.header_uninstall"}[cmd], "version", version.Version)
	detail := c.Msg.Text("cli.setup.header_detail", "scope", scope, "path", c.tilde(path))
	for _, l := range sv.Header(title, detail) {
		c.line(c.Out, l)
	}
}

// tilde shows the home directory of the person as ~.
func (c shared) tilde(path string) string {
	h := c.Platform.Home
	if h == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, h+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// endLine is the last line of a setup command, with a blank line around it on
// a colour terminal.
func (c shared) endLine(sv *steps.View, text, emphasis string) {
	if sv.Rich() {
		c.line(c.Out, "")
	}
	c.line(c.Out, sv.Tail(text, emphasis))
	if sv.Rich() {
		c.line(c.Out, "")
	}
}

// shortHome writes every path below the home directory of the person as ~.
func (c shared) shortHome(text string) string {
	h := c.Platform.Home
	if len(h) <= 1 {
		return text
	}
	return strings.ReplaceAll(text, h+string(filepath.Separator), "~"+string(filepath.Separator))
}
