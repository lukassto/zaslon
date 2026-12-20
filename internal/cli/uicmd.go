package cli

import (
	"context"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/update"
	"github.com/lukassto/zaslon/internal/version"
)

// UIHost starts the dashboard binary in the foreground and removes it. It is
// implemented by the composition root, so that the hook binary carries no code
// that listens on a socket: zaslon-ui is a separate program.
type UIHost interface {
	// Foreground runs bin with the terminal of this process until it ends and
	// returns its exit code.
	Foreground(ctx context.Context, bin string, args []string) int
	// Remove deletes a file.
	Remove(path string) error
	// Exists says whether a file is there.
	Exists(path string) bool
}

const uiBinary = "zaslon-ui"

// uiCmd is `zaslon ui`. The dashboard is a second, signed binary that is
// released in lockstep with this one. This command finds it, checks that the
// versions are equal, resolves the places of the guard and starts it.
type uiCmd struct{ shared }

func (c uiCmd) Run(ctx context.Context, args []string) int {
	res, rerr := c.resolve(nil)
	if rerr != nil {
		res = config.Resolved{Config: c.defaults(), Origins: map[string]config.Origin{}}
	}
	if c.refuseAgent("ui", res.Config) {
		return ExitFail
	}
	if len(args) > 0 && (args[0] == "install" || args[0] == "uninstall") {
		if !c.hasHost() {
			return ExitFail
		}
		if args[0] == "install" {
			return c.install(ctx, res, args[1:])
		}
		return c.uninstall(args[1:])
	}
	return c.start(ctx, res, args)
}

// hasHost says whether this build can start the dashboard, and says so when not.
func (c uiCmd) hasHost() bool {
	if c.UI == nil || c.Platform.Binary == "" {
		c.print(c.Err, "cli.ui.no_host")
		return false
	}
	return true
}

// uiPath is where zaslon-ui lives: next to this binary.
func (c uiCmd) uiPath() string {
	name := uiBinary
	if c.Platform.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(c.Platform.Binary), name)
}

func (c uiCmd) start(ctx context.Context, res config.Resolved, args []string) int {
	fs := c.newFlags("ui")
	noOpen := fs.Bool("no-open", false, "")
	port := fs.Int("port", 0, "")
	if done, code := c.parse(fs, args, "cli.usage.ui"); done {
		return code
	}
	if fs.NArg() > 0 || *port < 0 || *port > 65535 {
		return c.usageError("cli.usage.ui", "")
	}
	if !c.hasHost() {
		return ExitFail
	}
	bin := c.uiPath()
	if !c.ready(ctx, bin) {
		return ExitFail
	}
	out, ok := c.places(res.Config)
	if !ok {
		return ExitFail
	}
	if *noOpen {
		out = append(out, "--no-open")
	}
	if *port > 0 {
		out = append(out, "--port", strconv.Itoa(*port))
	}
	return c.UI.Foreground(ctx, bin, out)
}

// ready checks that zaslon-ui is installed and of this exact version.
func (c uiCmd) ready(ctx context.Context, bin string) bool {
	if !c.UI.Exists(bin) {
		c.printf(c.Err, "cli.ui.not_installed", "binary", filepath.Dir(c.Platform.Binary))
		return false
	}
	if got := c.uiVersion(ctx, bin); !hasWord(got, version.Version) {
		c.printf(c.Err, "cli.ui.version_mismatch", "ui", strings.TrimSpace(got), "zaslon", version.Version)
		return false
	}
	return true
}

// places are the arguments that tell the dashboard where the guard keeps its files.
func (c uiCmd) places(cfg config.Config) ([]string, bool) {
	state, err := c.stateDir(cfg)
	if err != nil {
		c.printf(c.Err, "cli.ui.state_failed", "error", c.errText(err))
		return nil, false
	}
	audit, err := c.auditPath(cfg)
	if err != nil {
		c.printf(c.Err, "cli.ui.state_failed", "error", c.errText(err))
		return nil, false
	}
	return []string{
		"--state-dir", state, "--audit-file", audit, "--config-dir", c.configRoot(), "--policy-file", c.userPolicy(cfg),
		"--zaslon", c.Platform.Binary, "--zaslon-version", version.Version, "--managed-config", c.Platform.ManagedConfig,
	}, true
}

func (c uiCmd) uiVersion(ctx context.Context, bin string) string {
	out, err := update.ExecRunner{MaxOutput: 1024}.Run(ctx, bin, []string{"--version"})
	if err != nil {
		return ""
	}
	return string(out)
}

func hasWord(text, want string) bool {
	for _, w := range strings.Fields(text) {
		if w == want {
			return true
		}
	}
	return false
}

// install fetches zaslon-ui of this exact version with the update machinery:
// the same cosign signature, checksum and attestation checks, the same
// confirmation on the terminal. The target is created empty first because the
// updater replaces a file that exists.
func (c uiCmd) install(ctx context.Context, res config.Resolved, args []string) int {
	target := c.uiPath()
	if !c.confirmWeakening("ui install") {
		return ExitFail
	}
	fresh := !c.UI.Exists(target)
	if fresh {
		if err := c.FS.WriteFile(target, nil, 0o755); err != nil {
			return c.fail(err)
		}
	}
	cmd, err := c.buildUI(res, target, "0.0.0")
	if err == nil {
		err = cmd.Run(ctx, append([]string{"--version", version.Version, "--force"}, args...), c.Out)
	}
	if err != nil {
		if fresh {
			_ = c.UI.Remove(target)
		}
		return updateCmd(c).updateFailure(err)
	}
	return ExitOK
}

// buildUI is the update command of the dashboard binary: the same release, the
// archive zaslon-ui_<version>_<os>_<arch>, and no post-install doctor because
// the dashboard has none.
func (c uiCmd) buildUI(res config.Resolved, target, current string) (*update.Command, error) {
	cfg, err := update.DefaultConfig()
	if err != nil {
		return nil, err
	}
	u := updateCmd(c)
	if cfg, err = u.applySettings(cfg, res); err != nil {
		return nil, err
	}
	cfg = cfg.Companion(uiBinary)
	runner := update.ExecRunner{MaxOutput: cfg.Limits.CommandOutputBytes}
	return update.New(cfg, update.Deps{
		HTTP: update.NewHTTPClient(cfg, nil), FS: update.OSFS{}, Runner: runner, Finder: runner, Validator: update.SettingsValidator{},
		Clock: clock{now: c.Now}, Prompter: update.NewReaderPrompter(cfg, c.In, c.Out, c.Platform.StdinTTY), Screen: updateCmd(c).updateScreen(), Env: c.Getenv,
		Platform: update.Platform{GOOS: c.Platform.GOOS, GOARCH: runtime.GOARCH}, Target: target, ProjectDir: c.projectDir(), CurrentVersion: current,
	})
}

func (c uiCmd) uninstall(args []string) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.ui", "")
	}
	target := c.uiPath()
	if !c.UI.Exists(target) {
		c.print(c.Out, "cli.ui.not_there")
		return ExitOK
	}
	if !c.confirmWeakening("ui uninstall") {
		return ExitFail
	}
	if err := c.UI.Remove(target); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.ui.removed", "path", target)
	return ExitOK
}

// updateUI brings zaslon-ui to the release when it is installed, after zaslon
// itself was updated: same tag, same checks. It is called with the arguments
// of `zaslon update`. The person has said yes to the update of zaslon, so the
// second one does not ask again. Nothing happens when zaslon-ui is not there.
func (c updateCmd) updateUI(ctx context.Context, res config.Resolved, args []string) int {
	ui := uiCmd(c)
	target := ui.uiPath()
	if c.UI == nil || !c.UI.Exists(target) {
		return ExitOK
	}
	c.printf(c.Out, "cli.ui.updating", "path", target)
	cmd, err := ui.buildUI(res, target, ui.installedVersion(ctx, target))
	if err == nil {
		err = cmd.Run(ctx, uiUpdateArgs(args), c.Out)
	}
	if err != nil {
		return c.updateFailure(err)
	}
	return ExitOK
}

// uiUpdateArgs are the arguments of the update of zaslon-ui: those of zaslon,
// and --yes when the first update was confirmed already.
func uiUpdateArgs(args []string) []string {
	out := append([]string(nil), args...)
	if changesBinary(args) && !slices.Contains(args, "--yes") && !slices.Contains(args, "-y") {
		out = append(out, "--yes")
	}
	return out
}

// installedVersion is the version zaslon-ui reports, or 0.0.0 when it reports none.
func (c uiCmd) installedVersion(ctx context.Context, bin string) string {
	for _, w := range strings.Fields(c.uiVersion(ctx, bin)) {
		if _, err := update.ParseVersion(w); err == nil {
			return w
		}
	}
	return "0.0.0"
}
