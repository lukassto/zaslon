package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/settings"
	"github.com/lukassto/zaslon/internal/steps"
)

// skillName is the folder and the name of the shipped skill.
const (
	skillName = "zaslon-learn"
	skillFile = "SKILL.md"
)

// skillDir is the skills folder of a scope: next to the host settings of the
// user, or inside the project. The managed scope has none.
func (c shared) skillDir(scope settings.Scope) (string, bool) {
	switch scope {
	case settings.ScopeUser:
		return filepath.Join(filepath.Dir(settings.UserFile(c.Platform.Home, c.Getenv(envClaudeConfig))), "skills", skillName), true
	case settings.ScopeProject, settings.ScopeLocal:
		return filepath.Join(c.Platform.Cwd, ".claude", "skills", skillName), true
	case settings.ScopeManaged:
		return "", false
	}
	return "", false
}

// installSkill copies the shipped skill into the skills folder of the scope.
// The skill only tells an agent to run two read-only commands, but it still
// changes what the agent is told to do, so it needs a yes from the person
// unless --yes was given.
func (c initCmd) installSkill(f settingsFlags) int {
	dir, ok := c.skillDir(settings.Scope(f.scope))
	if !ok || c.Skills == nil {
		return c.usageError("cli.usage.init", c.Msg.Text("cli.init.skill_scope", "scope", f.scope))
	}
	data, err := fs.ReadFile(c.Skills, skillName+"/"+skillFile)
	if err != nil {
		return c.fail(err)
	}
	target := filepath.Join(dir, skillFile)
	upToDate, err := c.skillUpToDate(target, data)
	switch {
	case err != nil:
		return c.fail(err)
	case upToDate:
		c.printf(c.Out, "cli.init.skill_unchanged", "path", target)
		return ExitOK
	case f.dryRun:
		c.printf(c.Out, "cli.init.skill_dry_run", "path", target)
		return ExitOK
	case !f.yes && !c.ttyAnswer("init", "cli.init.skill_confirm", "path", target):
		return ExitFail
	}
	return c.writeSkill(target, data)
}

// writeSkill writes the confirmed skill file and shows it as one step.
func (c initCmd) writeSkill(target string, data []byte) int {
	sv, err := c.stepView(stepSkill)
	if err != nil {
		return c.fail(err)
	}
	if sv.Rich() {
		c.line(c.Out, "")
	}
	sv.Begin()
	defer sv.End()
	if err := c.FS.WriteFile(target, data, privateFileMode); err != nil {
		sv.Fail(c.Msg.Text("cli.setup.failed"))
		sv.End()
		return c.fail(err)
	}
	sv.Finish(stepSkill, steps.OK, c.tilde(target))
	return ExitOK
}

// skillUpToDate says the installed skill already has the shipped content. A
// missing file is not up to date and not an error.
func (c initCmd) skillUpToDate(target string, data []byte) (bool, error) {
	current, err := c.FS.ReadFile(target)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", target, err)
	}
	return bytes.Equal(current, data), nil
}
