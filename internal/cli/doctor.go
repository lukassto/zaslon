package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/textcat"
)

// doctorCmd is `zaslon doctor [--json] [--update-check] [--timing] [--message-ids]`. Exit codes 0
// (all ok), 1 (warnings) and 2 (failures) come from internal/doctor.
type doctorCmd struct{ shared }

func (c doctorCmd) Run(ctx context.Context, args []string) int {
	fs := c.newFlags("doctor")
	asJSON := fs.Bool("json", false, "")
	updateCheck := fs.Bool("update-check", false, "")
	timing := fs.Bool("timing", false, "")
	messageIDs := fs.Bool("message-ids", false, "")
	if done, code := c.parse(fs, args, "cli.usage.doctor"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.doctor", "")
	}
	hint := c.Msg.Text("doctor.install_hint")
	if *messageIDs {
		c.Msg = markedMessages{c.Msg}
	}
	flags := map[string]string{}
	if *updateCheck {
		flags["update.check"] = "true"
	}
	if *timing {
		return c.runTiming(flags)
	}
	var checks []doctor.Check
	if home := c.homeCheck(); home != nil {
		checks = append(checks, *home)
	}
	res, err := c.resolve(flags)
	if err != nil {
		res = config.Resolved{Config: c.defaults()}
		if c.homeError() == nil { // the home check already says it
			checks = append(checks, c.configFailure(err))
		}
	}
	checks = append(checks, doctor.HostChecks(c.hostEnv(res.Config, hint, *messageIDs))...)
	checks = append(checks, c.zaslonChecks(res)...)
	if !*asJSON && c.stepScreen().Rich {
		return c.runRich(ctx, checks, *messageIDs).ExitCode()
	}
	rep := doctor.RunWith(ctx, checks, *messageIDs)
	if *asJSON {
		if err := doctor.RenderJSON(c.Out, rep); err != nil {
			return c.fail(err)
		}
	} else if err := doctor.RenderText(c.Out, rep, c.Platform.StdoutTTY && c.Getenv(envNoColor) == ""); err != nil {
		return c.fail(err)
	}
	return rep.ExitCode()
}

func (c doctorCmd) hostEnv(cfg config.Config, hint string, messageIDs bool) doctor.Env {
	return doctor.Env{
		FS:             c.SettingsFS,
		Runner:         c.Runner,
		Hook:           c.HookRunner,
		TempDir:        c.TempDir,
		LookPath:       c.LookPath,
		Getenv:         c.Getenv,
		Home:           c.Platform.Home,
		ConfigDir:      c.Getenv(envClaudeConfig),
		ProjectDir:     c.projectDir(),
		GOOS:           c.Platform.GOOS,
		InstallHint:    hint,
		MessageIDs:     messageIDs,
		VersionTimeout: cfg.VersionTimeout(),
		MinVersion:     cfg.Doctor.MinClaudeVersion,
		ClaudeCommand:  cfg.Doctor.ClaudeCommand,
		RequiredTools:  cfg.Doctor.RequiredTools,
	}
}

// markedMessages words every text of the doctor run as a mark of its id and
// parameters, the way the host checks do, so the dashboard can word the checks
// of Zaslon itself in its language too. The doctor package loads no language
// and this one does not either: it only passes the ids on.
type markedMessages struct{ messages.Messages }

// Text implements messages.Messages.
func (markedMessages) Text(key string, kv ...string) string { return textcat.Mark(key, kv...) }
