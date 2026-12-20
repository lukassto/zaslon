package cli

import (
	"context"
	"errors"
	"io"
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/banner"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/update"
	"github.com/lukassto/zaslon/internal/version"
)

// releasePath is the shape of update.url: the GitHub API address of the latest
// release of a repository.
// envColumns is the variable shells set to the width of the terminal.
const envColumns = "COLUMNS"

var releasePath = regexp.MustCompile(`^/repos/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/releases/latest$`)

// updateCmd is `zaslon update`. The flags belong to internal/update, which
// parses them, so this command only builds the update Command from the real
// implementations and passes the arguments through. A person runs it: it
// refuses inside an agent session here and again inside the update itself.
type updateCmd struct{ shared }

func (c updateCmd) Run(ctx context.Context, args []string) int {
	res, rerr := c.resolve(nil)
	if rerr != nil {
		// A broken or newer config must not block the update that may fix it.
		res = config.Resolved{Config: c.defaults(), Origins: map[string]config.Origin{}}
	}
	if c.refuseAgent("update", res.Config) || changesBinary(args) && !c.confirmWeakening("update") {
		return ExitFail
	}
	cmd, err := c.build(res)
	if err != nil {
		return c.updateFailure(err)
	}
	if err := cmd.Run(ctx, args, c.Out); err != nil {
		return c.updateFailure(err)
	}
	return c.updateUI(ctx, res, args)
}

// build wires internal/update to the real world.
func (c updateCmd) build(res config.Resolved) (*update.Command, error) {
	if c.Platform.Binary == "" {
		return nil, errors.New(c.Msg.Text("cli.update.no_binary"))
	}
	cfg, err := update.DefaultConfig()
	if err != nil {
		return nil, err
	}
	if cfg, err = c.applySettings(cfg, res); err != nil {
		return nil, err
	}
	runner := update.ExecRunner{MaxOutput: cfg.Limits.CommandOutputBytes}
	return update.New(cfg, update.Deps{
		HTTP:           update.NewHTTPClient(cfg, nil),
		FS:             update.OSFS{},
		Runner:         runner,
		Finder:         runner,
		Validator:      update.SettingsValidator{},
		Clock:          clock{now: c.Now},
		Prompter:       update.NewReaderPrompter(cfg, c.In, c.Out, c.Platform.StdinTTY),
		Screen:         c.updateScreen(),
		Env:            c.Getenv,
		Platform:       update.Platform{GOOS: c.Platform.GOOS, GOARCH: runtime.GOARCH},
		Target:         c.Platform.Binary,
		ProjectDir:     c.projectDir(),
		CurrentVersion: version.Version,
	})
}

// updateScreen tells the update what the output is. The rich look needs a
// colour terminal, the same test as the banner: not a terminal, NO_COLOR and
// TERM=dumb all give plain lines.
func (c updateCmd) updateScreen() update.Screen {
	width, _ := strconv.Atoi(c.Getenv(envColumns))
	return update.Screen{
		Rich:  banner.DetectMode(c.Getenv, c.Platform.StdoutTTY) != banner.None,
		Width: width, Home: c.Platform.Home, Sleep: time.Sleep,
	}
}

// applySettings maps update.url and update.timeout to the update config. A
// value the person did not set leaves the embedded update defaults alone: the
// repository is data of internal/update, and the config default of update.url
// is the address doctor asks, not a release channel choice.
func (c updateCmd) applySettings(cfg update.Config, res config.Resolved) (update.Config, error) {
	if setByPerson(res, "update.url") {
		u, err := url.Parse(res.Config.Update.URL)
		m := releasePath.FindStringSubmatch(u.Path)
		if err != nil || m == nil {
			return cfg, errors.New(c.Msg.Text("cli.update.bad_url", "value", res.Config.Update.URL))
		}
		cfg.APIBaseURL = u.Scheme + "://" + u.Host
		cfg.Repository = m[1]
	}
	if setByPerson(res, "update.timeout") {
		cfg.Timeouts.Request = res.Config.UpdateTimeout()
	}
	return cfg, nil
}

// updateFailure prints the finished sentence of the update and picks the exit
// code: a usage error is 2, everything else 1.
func (c updateCmd) updateFailure(err error) int {
	_, _ = io.WriteString(c.Err, c.Msg.Text("cli.error_plain", "error", err.Error())+"\n")
	if errors.Is(err, update.ErrUsage) {
		c.print(c.Err, "cli.usage.update")
		return ExitUsage
	}
	return ExitFail
}

// clock adapts the injected time source to update.Clock.
type clock struct{ now func() time.Time }

func (c clock) Now() time.Time { return c.now() }

// setByPerson reports whether a key came from the file, the environment or a
// flag instead of the embedded default.
func setByPerson(res config.Resolved, key string) bool {
	o, ok := res.Origins[key]
	return ok && o != config.OriginDefault
}
