package cli

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/replay"
	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/trust"
)

// replayCmd is `zaslon replay`: it judges past agent transcripts against the
// current policy. It only reads, and prints redacted text.
type replayCmd struct{ shared }

type replayFlags struct {
	agent, path, since, project, compare, format string
	top                                          int
}

func (c replayCmd) Run(ctx context.Context, args []string) int {
	fs := c.newFlags("replay")
	var f replayFlags
	fs.StringVar(&f.agent, "agent", "auto", "")
	fs.StringVar(&f.path, "path", "", "")
	fs.StringVar(&f.since, "since", "", "")
	fs.StringVar(&f.project, "project", "", "")
	fs.StringVar(&f.compare, "compare", "", "")
	fs.StringVar(&f.format, "format", "table", "")
	fs.IntVar(&f.top, "top", 0, "")
	if done, code := c.parse(fs, args, "cli.usage.replay"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.replay", "")
	}
	opts, code := c.replayOptions(f)
	if code != 0 {
		return code
	}
	rep, err := replay.Run(ctx, opts)
	if errors.Is(err, replay.ErrNoFiles) {
		c.printf(c.Err, "cli.replay.no_files")
		return ExitFail
	}
	if err != nil {
		return c.fail(err)
	}
	if f.format == "json" {
		return c.replayJSON(rep)
	}
	c.renderReplay(rep)
	return ExitOK
}

// replayOptions validates the flags and builds the options of the replay.
func (c replayCmd) replayOptions(f replayFlags) (replay.Options, int) {
	rc, err := replay.DefaultConfig()
	if err != nil {
		return replay.Options{}, c.fail(err)
	}
	formats := []replay.Format{replay.CodexFormat(rc), replay.ClaudeFormat(rc)}
	if problem := c.replayProblem(f); problem != "" {
		return replay.Options{}, c.usageError("cli.usage.replay", problem)
	}
	since, err := replay.ParseSince(f.since, c.Now())
	if err != nil {
		return replay.Options{}, c.usageError("cli.usage.replay", c.Msg.Text("cli.replay.bad_since", "error", err.Error()))
	}
	rfs, ok := c.FS.(replay.FS)
	if !ok {
		c.printf(c.Err, "cli.replay.no_fs")
		return replay.Options{}, ExitFail
	}
	res, err := c.resolve(nil)
	if err != nil {
		return replay.Options{}, c.fail(err)
	}
	primary, err := c.replayJudge(res.Config, "")
	if err != nil {
		return replay.Options{}, c.fail(err)
	}
	o := replay.Options{
		Config: rc, FS: rfs, Formats: formats, Agent: f.agent, Path: f.path, Home: c.Platform.Home, RootOverrides: replayRootOverrides(rc, c.Getenv),
		Since: since, Project: f.project, Top: f.top,
		Primary: replayEvaluator{judge: primary, msg: c.Msg, home: c.Platform.Home, maxSources: rc.Limits.MaxSources},
		Redact:  redactText,
	}
	if f.compare != "" {
		second, code := c.compareJudge(res.Config, rfs, f.compare)
		if code != 0 {
			return replay.Options{}, code
		}
		o.Compare = replayEvaluator{judge: second, msg: c.Msg, home: c.Platform.Home, maxSources: rc.Limits.MaxSources}
	}
	return o, 0
}

// replayProblem describes the first invalid flag value, or returns "".
func (c replayCmd) replayProblem(f replayFlags) string {
	switch {
	case f.format != "table" && f.format != "json":
		return c.Msg.Text("cli.replay.bad_format", "value", f.format)
	case f.agent != "auto" && f.agent != "claude" && f.agent != "codex":
		return c.Msg.Text("cli.replay.bad_agent", "value", f.agent)
	case f.top < 0:
		return c.Msg.Text("cli.replay.bad_top")
	}
	return ""
}

// redactText is the secrets redactor as a plain function.
func redactText(s string) string {
	out, _ := secrets.Redact(s)
	return out
}

// replayJudge builds an engine without the decoy registry, which a replay
// must not open, and optionally with another user policy file.
func (c replayCmd) replayJudge(cfg config.Config, userPolicy string) (app.Judge, error) {
	if userPolicy == "" {
		return c.engineWith(cfg, false, nil, nil)
	}
	trustPath, err := c.trustPath(cfg)
	if err != nil {
		return nil, err
	}
	wrappers, err := c.wrappers(cfg)
	if err != nil {
		return nil, err
	}
	protected, err := c.protectedPaths(cfg, trustPath)
	if err != nil {
		return nil, err
	}
	return c.engineOrError(EngineInput{
		Wrappers: wrappers, Config: cfg, Home: c.Platform.Home, UserPolicy: userPolicy,
		ProjectPolicy: filepath.Join(c.projectDir(), cfg.Policy.ProjectFile),
		Lookup:        c.policyLookup(cfg, false),
		Trust:         trust.Open(c.FS, trustPath), ProtectedPaths: protected,
	})
}

// compareJudge builds the second engine from RULES_DIR: a policy file, or a
// directory that holds one.
func (c replayCmd) compareJudge(cfg config.Config, rfs replay.FS, path string) (app.Judge, int) {
	info, err := rfs.Stat(path)
	if err != nil {
		return nil, c.fail(err)
	}
	file := path
	if info.IsDir() {
		file = filepath.Join(path, policyFileName)
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(c.Platform.Cwd, file)
	}
	j, err := c.replayJudge(cfg, file)
	if err != nil {
		return nil, c.fail(err)
	}
	return j, 0
}

// replayRootOverrides reads the variables that relocate the data folder of
// an agent (CLAUDE_CONFIG_DIR, CODEX_HOME). A relative value is ignored, as
// the hosts do not define it.
func replayRootOverrides(rc replay.Config, getenv func(string) string) map[string]string {
	out := map[string]string{}
	for name, r := range rc.RootEnv {
		if dir := getenv(r.Env); filepath.IsAbs(dir) {
			out[name] = filepath.Join(dir, r.Sub)
		}
	}
	return out
}
