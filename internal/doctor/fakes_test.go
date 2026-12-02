package doctor

import (
	"context"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

type fakeFile struct {
	data []byte
	mode fs.FileMode
	dir  bool
}

// fakeFS is an in-memory settings.ReadFS.
type fakeFS struct {
	files map[string]fakeFile
	errs  map[string]error
}

func newFS() *fakeFS { return &fakeFS{files: map[string]fakeFile{}, errs: map[string]error{}} }

func (f *fakeFS) addFile(p, content string, mode fs.FileMode) *fakeFS {
	f.files[p] = fakeFile{data: []byte(content), mode: mode}
	return f
}

func (f *fakeFS) addDir(p string, mode fs.FileMode) *fakeFS {
	f.files[p] = fakeFile{mode: mode | fs.ModeDir, dir: true}
	return f
}

type info struct {
	name string
	f    fakeFile
}

func (i info) Name() string       { return i.name }
func (i info) Size() int64        { return int64(len(i.f.data)) }
func (i info) Mode() fs.FileMode  { return i.f.mode }
func (i info) ModTime() time.Time { return time.Time{} }
func (i info) IsDir() bool        { return i.f.dir }
func (i info) Sys() any           { return nil }

func (i info) Type() fs.FileMode          { return i.f.mode.Type() }
func (i info) Info() (fs.FileInfo, error) { return i, nil }

func (f *fakeFS) ReadFile(p string) ([]byte, error) {
	if err := f.errs[p]; err != nil {
		return nil, err
	}
	file, ok := f.files[p]
	if !ok || file.dir {
		return nil, fs.ErrNotExist
	}
	return file.data, nil
}

func (f *fakeFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if err := f.errs[p]; err != nil {
		return nil, err
	}
	var out []fs.DirEntry
	for name, file := range f.files {
		if path.Dir(name) == p {
			out = append(out, info{path.Base(name), file})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	if len(out) == 0 {
		if _, ok := f.files[p]; !ok {
			return nil, fs.ErrNotExist
		}
	}
	return out, nil
}

func (f *fakeFS) Stat(p string) (fs.FileInfo, error) {
	if file, ok := f.files[p]; ok {
		return info{path.Base(p), file}, nil
	}
	return nil, fs.ErrNotExist
}

func (f *fakeFS) Lstat(p string) (fs.FileInfo, error) { return f.Stat(p) }

// fakeRunner returns canned output for a command.
type fakeRunner struct {
	out   string
	err   error
	block bool
	calls []string
}

func (r *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if r.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return []byte(r.out), r.err
}

const (
	goodBin = "/opt/zaslon/bin/zaslon"
	project = "/work/proj"
)

func settingsWith(bin string, onFailure bool, matcher string) string {
	of := ""
	if onFailure {
		of = `,"onFailure":"block"`
	}
	hook := func(arg string) string {
		return `[{"matcher":"` + matcher + `","hooks":[{"type":"command","command":"` + bin + ` hook ` + arg + `"` + of + `}]}]`
	}
	return `{"hooks":{"PreToolUse":` + hook("pre") + `,"PostToolUse":` + hook("post") + `,"UserPromptSubmit":[{"hooks":[{"type":"command","command":"` + bin + ` hook prompt"}]}]}}`
}

const fullMatcher = "*"

// legacyMatcher is the tool list that older installs registered. It leaves
// every tool that is not on it unguarded.
const legacyMatcher = "^(Bash|PowerShell|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|WebFetch|WebSearch|Task|Agent|mcp__.*)$"

// healthyFS is a complete good installation.
func healthyFS() *fakeFS {
	return newFS().
		addDir("/opt/zaslon/bin", 0o755).
		addFile(goodBin, "bin", 0o755).
		addDir(project, 0o755).
		addFile("/home/u/.claude/settings.json", settingsWith(goodBin, true, fullMatcher), 0o600)
}

func testEnv(f *fakeFS, r Runner) Env {
	return Env{FS: f, Runner: r, Home: "/home/u", ProjectDir: project, GOOS: "linux"}
}
