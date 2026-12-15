package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/shell"
	"github.com/lukassto/zaslon/internal/taint"
)

// fakeFS is an in-memory FileSystem: files hold policy text, links map a path
// to its target.
type fakeFS struct {
	files map[string]string
	links map[string]string
	fold  bool
}

func (f *fakeFS) EvalSymlinks(p string) (string, error) {
	cur := path.Clean(p)
	t, ok := f.links[cur]
	if !ok {
		if _, exists := f.files[cur]; exists {
			return cur, nil
		}
		return "", fs.ErrNotExist
	}
	for range 8 {
		next, more := f.links[t]
		if !more {
			break
		}
		t = next
	}
	return t, nil
}

func (f *fakeFS) ReadFile(p string) ([]byte, error) {
	if s, ok := f.files[p]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

// ReadDir lists the files directly below dir, like a real directory listing.
func (f *fakeFS) ReadDir(dir string) ([]string, error) {
	dir = path.Clean(dir)
	var names []string
	found := dir == "/"
	for p := range f.files {
		if path.Dir(p) == dir {
			names = append(names, path.Base(p))
		}
		if strings.HasPrefix(p, dir+"/") {
			found = true
		}
	}
	if !found {
		return nil, fs.ErrNotExist
	}
	return names, nil
}

func (f *fakeFS) CaseInsensitive() bool { return f.fold }

// testEnv is the call environment of the tests.
const (
	testCwd  = "/work/proj"
	testHome = "/home/u"
)

func newEngine(tb testing.TB, opts Options) *Engine {
	tb.Helper()
	if opts.FS == nil {
		opts.FS = &fakeFS{}
	}
	opts.CheckBuiltinExamples = true
	if opts.Shell == nil {
		opts.Shell = testShell(tb)
	}
	if opts.Credentials == nil {
		opts.Credentials = testCreds(tb)
	}
	e, err := New(opts)
	if err != nil {
		tb.Fatalf("New: %v", err)
	}
	return e
}

func bash(cmd string) Call {
	return Call{Tool: "Bash", Command: cmd, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}
}

func untrusted() taint.State {
	return taint.State{Tainted: true, Tier: taint.TierUntrusted, Sources: []taint.Source{{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}}}
}

var (
	shellOnce    sync.Once
	shellInst    *shell.Analyzer
	errShellInit error
)

// testShell builds the shell analyzer once for all tests, like the composition
// root does for the real binary.
func testShell(tb testing.TB) *shell.Analyzer {
	tb.Helper()
	shellOnce.Do(func() { shellInst, errShellInit = shell.New(shell.Options{}) })
	if errShellInit != nil {
		tb.Fatal(errShellInit)
	}
	return shellInst
}

func file(tool string, write bool, paths ...string) Call {
	return Call{Tool: tool, Paths: paths, Write: write, Cwd: testCwd, ProjectDir: testCwd, Home: testHome}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func mustTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

var (
	credsOnce sync.Once
	credsInst SecretsCatalogue
	errCreds  error
)

// testCreds builds the credential catalogue once for all tests.
func testCreds(tb testing.TB) SecretsCatalogue {
	tb.Helper()
	credsOnce.Do(func() {
		r, err := secrets.New(secrets.Options{})
		credsInst, errCreds = NewSecretsCatalogue(r), err
	})
	if errCreds != nil {
		tb.Fatal(errCreds)
	}
	return credsInst
}
