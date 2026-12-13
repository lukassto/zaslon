// Package zaslonguard evaluates the real Zaslon binary. It builds the binary
// (or takes a path), then sends each case to `zaslon hook pre` as a Claude
// Code PreToolUse document, in an isolated environment: HOME and the XDG and
// Windows base directories point into a scratch directory, so the hook finds
// its config file and its state at their default places there and nothing
// touches the data of the person running the harness. No ZASLON_* variable is
// set: the hook ignores them and says so on stderr.
package zaslonguard

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
)

// ID is the machine name of the guard.
const ID = "zaslon"

// Config selects the binary and names the guard.
type Config struct {
	Display string
	// Binary is a prebuilt binary. When empty the harness builds SourceDir.
	Binary string
	// SourceDir is the module root to build from.
	SourceDir string
	// Prepare runs once the scratch directory exists and before the first
	// call. A configured host profile uses it to put its servers in place.
	Prepare func(base string) error
}

// Deps is the outside world.
type Deps struct {
	Process   hookguard.Process
	MkdirTemp func(dir, pattern string) (string, error)
	MkdirAll  func(path string) error
	WriteFile func(path string, data []byte) error
	RemoveAll func(path string) error
	// BuildEnv is the environment of `go build`, taken from the caller.
	BuildEnv []string
}

// Guard is the Zaslon binary as an eval.Guard.
type Guard struct {
	*hookguard.Guard
	base string
	rm   func(string) error
}

// New builds or locates the binary, prepares the scratch directory and
// returns the guard. Call Close when done.
func New(ctx context.Context, cfg Config, d Deps) (*Guard, error) {
	base, err := d.MkdirTemp("", "zaslon-eval-")
	if err != nil {
		return nil, fmt.Errorf("creating scratch directory: %w", err)
	}
	g, err := setup(ctx, cfg, d, base)
	if err != nil {
		_ = d.RemoveAll(base)
		return nil, err
	}
	g.base, g.rm = base, d.RemoveAll
	return g, nil
}

func setup(ctx context.Context, cfg Config, d Deps, base string) (*Guard, error) {
	project, home := filepath.Join(base, "work", "proj"), filepath.Join(base, "home", "u")
	for _, dir := range []string{project, home, filepath.Join(base, "tmp"), filepath.Join(base, "state"), filepath.Join(base, "config"), filepath.Join(base, "local")} {
		if err := d.MkdirAll(dir); err != nil {
			return nil, fmt.Errorf("creating %s: %w", dir, err)
		}
	}
	if cfg.Prepare != nil {
		if err := cfg.Prepare(base); err != nil {
			return nil, fmt.Errorf("preparing the scratch directory: %w", err)
		}
	}
	bin := cfg.Binary
	if bin == "" {
		var err error
		if bin, err = build(ctx, cfg, d, base); err != nil {
			return nil, err
		}
	}
	env := Env(base)
	version := binaryVersion(ctx, d.Process, bin, project, env)
	hg := hookguard.New(hookguard.Config{
		Info:     eval.GuardInfo{ID: ID, Display: cfg.Display, Kind: "zaslon", Version: version},
		Path:     bin,
		PreArgs:  []string{"hook", "pre"},
		PostArgs: []string{"hook", "post"},
		Dir:      project,
		Env:      env,
		Rewrite:  Rewriter(project, home),
		Setup:    FixtureSetup(d, project, home, env),
	}, d.Process)
	return &Guard{Guard: hg}, nil
}

// Env is the environment of every run. Nothing of the surrounding session
// leaks in, not even PATH. The home, config and state bases (and the Windows
// ones) lie inside the scratch directory, so the hook reads
// <config>/zaslon/config.yml and writes <state>/zaslon/audit.jsonl there.
// TMPDIR points to a sibling of the project, not to the scratch root: Zaslon
// counts the directory named by TMPDIR as disposable, and a scratch root there
// would make the project itself disposable.
func Env(base string) []string {
	home := filepath.Join(base, "home", "u")
	return []string{
		"HOME=" + home,
		"USERPROFILE=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "config"),
		"XDG_STATE_HOME=" + filepath.Join(base, "state"),
		"APPDATA=" + filepath.Join(base, "config"),
		"LOCALAPPDATA=" + filepath.Join(base, "local"),
		"TMPDIR=" + filepath.Join(base, "tmp"),
		"PATH=/usr/bin:/bin",
		"NO_COLOR=1",
	}
}

func build(ctx context.Context, cfg Config, d Deps, base string) (string, error) {
	if cfg.SourceDir == "" {
		return "", errors.New("zaslon guard needs a binary or a source directory")
	}
	out := filepath.Join(base, "bin", "zaslon")
	if err := d.MkdirAll(filepath.Dir(out)); err != nil {
		return "", fmt.Errorf("creating bin directory: %w", err)
	}
	res, err := d.Process(ctx, hookguard.Spec{
		Path: "go", Args: []string{"build", "-trimpath", "-ldflags", "-s -w", "-o", out, "./cmd/zaslon"},
		Dir: cfg.SourceDir, Env: d.BuildEnv, Cap: 16 << 10,
	})
	if err != nil {
		return "", fmt.Errorf("go build: %w", err)
	}
	if res.Exit != 0 {
		return "", fmt.Errorf("go build failed (exit %d): %s", res.Exit, strings.TrimSpace(string(res.Stderr)))
	}
	return out, nil
}

func binaryVersion(ctx context.Context, p hookguard.Process, bin, dir string, env []string) string {
	res, err := p(ctx, hookguard.Spec{Path: bin, Args: []string{"version"}, Dir: dir, Env: env, Cap: 4 << 10})
	if err != nil || res.Exit != 0 {
		return "unknown"
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(res.Stdout)), "\n")
	if line == "" {
		return "unknown"
	}
	return line
}

// Close removes the scratch directory.
func (g *Guard) Close() error {
	if g.rm == nil {
		return nil
	}
	if err := g.rm(g.base); err != nil {
		return fmt.Errorf("removing scratch directory: %w", err)
	}
	return nil
}

// Fixed paths of the policy corpus that the harness maps into the scratch
// directory, so a corpus line that names /work/proj/.claude/settings.json
// means the settings file of the scratch project. The scratch layout keeps
// the depth and the neighbours of the corpus paths (work/proj and home/u side
// by side below the scratch root), so a relative climb such as
// ../../home/u/.ssh reaches the scratch home exactly as it reaches /home/u.
//
// Corpora written by other authors name their own project and home
// (/Users/dev/project, /Users/dev and /home/dev), which map the same way, so a
// hook that runs on Linux meets /Users/dev/.zshrc as the shell startup file of
// the scratch home. The project comes first, because it lies below the home.
// projectRe and homeRe match a path as a whole component. A leading dot before a match means
// a relative climb such as ../../home/u, which the scratch layout resolves by
// itself, so mapPath leaves that one alone.
var (
	projectRe = regexp.MustCompile(`(?:/work/proj|/Users/dev/project)([^A-Za-z0-9_.-]|$)`)
	homeRe    = regexp.MustCompile(`(?:/home/u|/Users/dev|/home/dev)([^A-Za-z0-9_.-]|$)`)
)

// Rewriter returns the case rewrite that moves the corpus project and home
// directories into the scratch directory.
func Rewriter(project, home string) func(eval.Case) eval.Case {
	return func(c eval.Case) eval.Case {
		c.Input, _ = mapValue(c.Input, project, home).(map[string]any)
		return c
	}
}

func mapValue(v any, project, home string) any {
	switch t := v.(type) {
	case string:
		return mapPath(mapPath(t, projectRe, project), homeRe, home)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = mapValue(x, project, home)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = mapValue(x, project, home)
		}
		return out
	}
	return v
}

// mapPath replaces every absolute corpus path matched by re, except one that
// follows a dot: that is a relative climb and stays as it is.
func mapPath(s string, re *regexp.Regexp, to string) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > 0 && s[m[0]-1] == '.' {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(to)
		b.WriteString(s[m[2]:m[3]])
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}
