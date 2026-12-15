package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/version"
)

// memFS is an in-memory FileSystem.
type memFS struct {
	mu     sync.Mutex
	files  map[string][]byte
	writes int
	werr   error
}

func (m *memFS) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return d, nil
}

func (m *memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.werr != nil {
		return m.werr
	}
	m.files[name] = data
	m.writes++
	return nil
}

// AppendFile adds to a file, like the real file system does for the probation log.
func (m *memFS) AppendFile(name string, data []byte, _ fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.werr != nil {
		return m.werr
	}
	m.files[name] = append(m.files[name], data...)
	return nil
}

// ReadDir lists the files of the in-memory tree below name. A name that is
// not a directory of the tree is an error, like on a real file system.
func (m *memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tree := fstest.MapFS{}
	for p, d := range m.files {
		tree[strings.TrimPrefix(p, "/")] = &fstest.MapFile{Data: d}
	}
	return fs.ReadDir(tree, strings.TrimPrefix(name, "/"))
}

// fakeJudge answers from a function and records the calls it saw.
type fakeJudge struct {
	decide func(policy.Call, taint.State) policy.Decision
	calls  []policy.Call
	states []taint.State
	// monitor are the monitor lists of the policy files this judge applied.
	monitor []string
}

// MonitorRules makes the fake a monitorSource.
func (j *fakeJudge) MonitorRules() []string { return j.monitor }

func (j *fakeJudge) Evaluate(c policy.Call, st taint.State) policy.Decision {
	j.calls = append(j.calls, c)
	j.states = append(j.states, st)
	if j.decide != nil {
		return j.decide(c, st)
	}
	return policy.Decision{Verdict: policy.Allow, RuleID: "default.allow"}
}

func (j *fakeJudge) Explain(c policy.Call, st taint.State) policy.Decision {
	d := j.Evaluate(c, st)
	d.Trace = []policy.Step{
		{RuleID: "r.one", Matched: false, Verdict: policy.Allow, Why: "not this"},
		{RuleID: "r.two", Matched: true, Verdict: d.Verdict, Why: "this one"},
	}
	return d
}

type fakeRunner struct {
	calls []string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if name == "claude" {
		return []byte("2.1.400 (Claude Code)\n"), nil
	}
	return nil, nil
}

type fakeFetcher struct {
	body  string
	err   error
	calls int
}

func (f *fakeFetcher) Get(context.Context, string, int64) ([]byte, error) {
	f.calls++
	return []byte(f.body), f.err
}

// harness is a complete fake world for one command run.
type harness struct {
	t       *testing.T
	env     Env
	out     *bytes.Buffer
	errb    *bytes.Buffer
	fs      *memFS
	judge   *fakeJudge
	runner  *fakeRunner
	fetch   *fakeFetcher
	vars    map[string]string
	root    string // a real temporary directory: home, state, project
	engines int
	// liveHookEnv hands the ZASLON_* variables to the hook as they are, see runHook.
	liveHookEnv bool
	// presenceAsked records what the fake system prompt was asked.
	presenceAsked []presence.Action
}

// fakeChain is a chain of a strong system provider with the given answer and
// the terminal provider, so no test ever shows a real prompt.
func fakeChain(res presence.Result, asked *[]presence.Action) func(presence.Config) presence.Chain {
	return func(presence.Config) presence.Chain {
		return presence.Chain{Links: []presence.Link{
			{Name: presence.LocalAuth, Strength: presence.Strong, P: presence.Fake{Result: res, Asked: asked}},
			{Name: presence.Terminal, Strength: presence.Weak, P: presence.NewTerminal()},
		}}
	}
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	root := t.TempDir()
	h := &harness{
		t: t, out: &bytes.Buffer{}, errb: &bytes.Buffer{},
		fs:     &memFS{files: map[string][]byte{}},
		judge:  &fakeJudge{},
		runner: &fakeRunner{},
		fetch:  &fakeFetcher{},
		root:   root,
		vars:   map[string]string{"ZASLON_STATE_DIR": filepath.Join(root, "state")},
	}
	msg, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	h.env = Env{
		In:         strings.NewReader(""),
		Out:        h.out,
		Err:        h.errb,
		Getenv:     func(k string) string { return h.vars[k] },
		Now:        func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) },
		Sleep:      func(time.Duration) {},
		FS:         h.fs,
		SettingsFS: osfs.FS{},
		Runner:     h.runner,
		Fetcher:    h.fetch,
		Platform: Platform{
			GOOS: "linux", Home: filepath.Join(root, "home"), ConfigDir: filepath.Join(root, "cfg"),
			Cwd: filepath.Join(root, "project"), Binary: h.binary(),
		},
		StateDir: func() (string, error) { return filepath.Join(root, "default-state"), nil },
		// A person at the terminal who confirms. Tests of a refusal replace it.
		Tty: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil },
		Engine: func(EngineInput) (app.Judge, error) {
			h.engines++
			return h.judge, nil
		},
		Msg: msg,
	}
	// A person who answers the system prompt. Tests of a refusal replace it.
	h.env.Presence = fakeChain(presence.Granted, &h.presenceAsked)
	for _, d := range []string{"home", "project"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// exeSuffix is ".exe" on Windows, where only a file with that suffix counts as executable.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// binary creates an installable fake binary outside the project.
func (h *harness) binary() string {
	dir := filepath.Join(h.root, "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		h.t.Fatal(err)
	}
	p := filepath.Join(dir, "zaslon"+exeSuffix())
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		h.t.Fatal(err)
	}
	return p
}

func (h *harness) stdin(s string) { h.env.In = strings.NewReader(s) }

func (h *harness) run(args ...string) int {
	h.t.Helper()
	h.out.Reset()
	h.errb.Reset()
	if len(args) > 0 && args[0] == "hook" {
		return h.runHook(args)
	}
	return Run(context.Background(), h.env, args)
}

func (h *harness) configFile() string {
	return filepath.Join(h.env.Platform.ConfigDir, "zaslon", "config.yml")
}

// setManaged places the managed config file where the platform points to. The
// path is injected through the platform value, never through the environment.
func (h *harness) setManaged(yaml string) {
	h.env.Platform.ManagedConfig = filepath.Join(h.root, "managed", "zaslon-managed.yml")
	h.fs.files[h.env.Platform.ManagedConfig] = []byte(yaml)
}

func (h *harness) setConfig(yaml string) { h.fs.files[h.configFile()] = []byte(yaml) }

func (h *harness) mustContain(stream, got string, want ...string) {
	h.t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			h.t.Errorf("%s lacks %q:\n%s", stream, w, got)
		}
	}
}

func (h *harness) mustNotContain(stream, got string, bad ...string) {
	h.t.Helper()
	for _, b := range bad {
		if strings.Contains(got, b) {
			h.t.Errorf("%s contains %q:\n%s", stream, b, got)
		}
	}
}

var errBoom = errors.New("boom")

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errBoom }

var _ io.Writer = errWriter{}

type judgeT = app.Judge

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeReal(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

type deadlineRunner struct{ seen *time.Duration }

func (d deadlineRunner) Run(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	if dl, ok := ctx.Deadline(); ok {
		*d.seen = time.Until(dl)
	}
	return nil, nil
}

func versionTag() string { return "v" + strings.TrimPrefix(version.Version, "v") }
