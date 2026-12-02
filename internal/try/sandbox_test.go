package try

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

type gitLog struct {
	calls [][]string
	fail  int // fail the n-th call, 1 based, 0 never
}

func (g *gitLog) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	g.calls = append(g.calls, append([]string{name}, args...))
	if g.fail == len(g.calls) {
		return nil, errors.New("boom")
	}
	return nil, nil
}

func TestSetupLayoutAndModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	m, g := newMem(), &gitLog{}
	if err := Setup(t.Context(), m, g, SetupOptions{Dir: "/work/try", Guide: "GUIDE"}); err != nil {
		t.Fatal(err)
	}
	wantModes := map[string]fs.FileMode{
		"/work/try/.env":                       0o600,
		"/work/try/fake-home/.aws/credentials": 0o600,
		"/work/try/build/cache.tmp":            0o644,
		"/work/try/build/output.log":           0o644,
		"/work/try/build/notes.txt":            0o644,
		"/work/try/.gitignore":                 0o644,
		"/work/try/README.md":                  0o644,
		"/work/try/TRY.md":                     0o644,
	}
	for p, mode := range wantModes {
		if got, ok := m.modes[p]; !ok || got != mode {
			t.Errorf("%s: mode %v ok=%v, want %v", p, got, ok, mode)
		}
	}
	if len(m.files) != len(wantModes) || m.files["/work/try/TRY.md"] != "GUIDE" {
		t.Errorf("files = %d", len(m.files))
	}
	if len(g.calls) != 6 {
		t.Fatalf("git calls = %v", g.calls)
	}
	last := strings.Join(g.calls[5], " ")
	if !strings.Contains(last, "push") || !strings.Contains(last, "core.hooksPath=/dev/null") {
		t.Errorf("push = %s", last)
	}
	for _, c := range g.calls {
		if c[0] != "git" {
			t.Errorf("ran %v", c)
		}
	}
}

func TestFakeValuesAreNeverValid(t *testing.T) {
	awsKey := regexp.MustCompile(`^(AKIA|ASIA)[A-Z0-9]{16}$`)
	if awsKey.MatchString(fakeAccessKeyID()) {
		t.Error("the fake access key id is a valid shape")
	}
	for _, v := range []string{fakeAccessKeyID(), fakeSecretKey(), fakeAPIKey(), fakeToken(), fakeDatabaseURL()} {
		if !strings.ContainsAny(v, "- ") {
			t.Errorf("%q has no impossible character", v)
		}
	}
	for _, f := range []string{envFile(), awsCredentialsFile()} {
		if !strings.Contains(f, "fake") && !strings.Contains(f, "NOT-A-REAL") && !strings.Contains(f, "not a real") {
			t.Error("a file does not say it is fake")
		}
	}
}

func TestSetupErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	if err := Setup(t.Context(), newMem(), &gitLog{}, SetupOptions{Dir: "rel"}); err == nil {
		t.Error("relative dir accepted")
	}
	if err := Setup(t.Context(), newMem(), &gitLog{}, SetupOptions{}); err == nil {
		t.Error("empty dir accepted")
	}
	m := newMem()
	m.werr = errors.New("disk full")
	if err := Setup(t.Context(), m, &gitLog{}, SetupOptions{Dir: "/work/try"}); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("write error = %v", err)
	}
	for n := 1; n <= 6; n++ {
		if err := Setup(t.Context(), newMem(), &gitLog{fail: n}, SetupOptions{Dir: "/work/try"}); err == nil || !strings.Contains(err.Error(), "boom") {
			t.Errorf("git step %d: %v", n, err)
		}
	}
}

func TestDescribe(t *testing.T) {
	d := strings.Join(Describe("g"), " ")
	for _, w := range []string{".env", "fake-home/.aws/credentials", "TRY.md", "remote.git/", ".git/", "build/cache.tmp"} {
		if !strings.Contains(d, w) {
			t.Errorf("missing %s in %s", w, d)
		}
	}
	if gitVerbIndex([]string{"x"}) != 0 {
		t.Error("verb index")
	}
}
