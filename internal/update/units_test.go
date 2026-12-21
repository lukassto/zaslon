package update

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGHVerifier(t *testing.T) {
	cfg, _ := DefaultConfig()
	var gotPath string
	var gotArgs []string
	runner := &fakeRunner{fn: func(path string, args []string) ([]byte, error) {
		gotPath, gotArgs = path, args
		return []byte("verified"), nil
	}}
	v := NewGHVerifier(cfg, fakeFinder{path: "/opt/gh"}, runner)
	if err := v.Verify(t.Context(), "/tmp/x/checksums.txt"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/opt/gh" || gotArgs[2] != "/tmp/x/checksums.txt" || gotArgs[4] != "lukassto/zaslon" {
		t.Fatalf("%s %v", gotPath, gotArgs)
	}
	v.Finder = fakeFinder{}
	var e *Error
	if err := v.Verify(t.Context(), "f"); !errors.Is(err, ErrAttestationUnavailable) || !errors.As(err, &e) || e.Key != reasonGHMissing {
		t.Fatalf("err = %v", err)
	}
	v.Finder = fakeFinder{path: "/opt/gh"}
	v.Runner = &fakeRunner{fn: func(string, []string) ([]byte, error) { return nil, errors.New("not logged in") }}
	if err := v.Verify(t.Context(), "f"); !errors.Is(err, ErrAttestationUnavailable) || !errors.As(err, &e) || e.Key != reasonGHLoggedOut {
		t.Fatalf("err = %v", err)
	}
	v.Finder = fakeFinder{path: "/opt/gh"}
}

func TestGHVerifierFailureDetail(t *testing.T) {
	cfg, _ := DefaultConfig()
	long := strings.Repeat("e", 5000)
	for _, out := range []string{long, ""} {
		runner := &fakeRunner{fn: func(_ string, args []string) ([]byte, error) {
			if args[0] == "auth" {
				return nil, nil
			}
			return []byte(out), errors.New("exit status 1")
		}}
		err := NewGHVerifier(cfg, fakeFinder{path: "/gh"}, runner).Verify(t.Context(), "f")
		var e *Error
		if !errors.Is(err, ErrAttestationFailed) || !errors.As(err, &e) || len(e.Params[1]) > int(cfg.Limits.CommandOutputBytes) || e.Params[1] == "" {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestVersionChecker(t *testing.T) {
	want, _ := ParseVersion("1.2.0")
	for out, ok := range map[string]bool{
		"zaslon 1.2.0 (abc, 2026)": true, "zaslon v1.2.0": true, "zaslon 1.2.1": false, "zaslon 11.2.0": false,
		"zaslon 1.2.0-rc.1": false, "": false,
	} {
		v := VersionChecker{Runner: &fakeRunner{fn: func(string, []string) ([]byte, error) { return []byte(out), nil }}, Args: []string{"version"}, Timeout: time.Second}
		if err := v.Check(t.Context(), "/b", want); (err == nil) != ok {
			t.Errorf("%q: err = %v", out, err)
		}
	}
	v := VersionChecker{Runner: &fakeRunner{fn: func(string, []string) ([]byte, error) { return nil, errors.New("x") }}, Timeout: time.Second}
	if err := v.Check(t.Context(), "/b", want); !errors.Is(err, ErrVersionCheck) {
		t.Fatalf("err = %v", err)
	}
}

func TestReaderPrompter(t *testing.T) {
	cfg, _ := DefaultConfig()
	for in, want := range map[string]bool{"y\n": true, "YES\n": true, "\tyes\n": true, "n\n": false, "\n": false, "": false, "y": true, strings.Repeat("y", 300) + "\n": false} {
		var out strings.Builder
		p := NewReaderPrompter(cfg, strings.NewReader(in), &out, true)
		got, err := p.Confirm("Go?", false)
		if err != nil || got != want || !strings.HasPrefix(out.String(), "Go?") || !p.Interactive() {
			t.Errorf("%q: got %v %v", in, got, err)
		}
	}
}

func TestCheckerRelations(t *testing.T) {
	rel := Release{Version: Version{Major: 1, Minor: 2}}
	src := fakeSource{rel: rel}
	for cur, want := range map[string]Relation{"1.1.0": RelationNewer, "1.2.0": RelationSame, "1.3.0": RelationOlder, "dev": RelationUnknown} {
		res, err := Checker{Source: src, Clock: &fakeClock{}}.Check(t.Context(), CheckOptions{Current: cur})
		if err != nil || res.Relation != want {
			t.Errorf("%s: %v %v", cur, res.Relation, err)
		}
	}
	if _, err := (Checker{Source: src, Clock: &fakeClock{}}).Check(t.Context(), CheckOptions{Version: "zz"}); !errors.Is(err, ErrUsage) {
		t.Fatalf("err = %v", err)
	}
}

type fakeSource struct{ rel Release }

func (f fakeSource) Latest(context.Context) (Release, error)             { return f.rel, nil }
func (f fakeSource) ByVersion(context.Context, Version) (Release, error) { return f.rel, nil }

func TestCleanNotes(t *testing.T) {
	if got := cleanNotes("a\r\nb\tc\x00d�", 100); got != "a\nb\tc?d?" {
		t.Errorf("got %q", got)
	}
	if got := cleanNotes(strings.Repeat("é", 100), 11); len(got) > 11 || strings.ContainsRune(got, '�') {
		t.Errorf("got %q", got)
	}
}

func TestExecRunner(t *testing.T) {
	r := ExecRunner{MaxOutput: 5}
	p, err := r.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	out, err := r.Run(t.Context(), p, []string{"-c", "echo 1234567890"})
	if err != nil || string(out) != "12345" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if _, err := r.Run(t.Context(), p, []string{"-c", "exit 3"}); err == nil {
		t.Fatal("want error")
	}
	if _, err := r.LookPath("definitely-not-a-command-zz"); err == nil {
		t.Fatal("want error")
	}
}

// failFS injects faults into a real FS.
type failFS struct {
	OSFS
	renameFail func(oldPath, newPath string) bool
	chmodFail  bool
	createFail func(name string) bool
	openFail   bool
	statFail   bool
}

func (f failFS) Rename(o, n string) error {
	if f.renameFail != nil && f.renameFail(o, n) {
		return errors.New("rename failed")
	}
	return f.OSFS.Rename(o, n)
}

func (f failFS) Chmod(n string, m fs.FileMode) error {
	if f.chmodFail {
		return errors.New("chmod failed")
	}
	return f.OSFS.Chmod(n, m)
}

func (f failFS) Create(n string, p fs.FileMode) (io.WriteCloser, error) {
	if f.createFail != nil && f.createFail(n) {
		return nil, errors.New("create failed")
	}
	return f.OSFS.Create(n, p)
}

func (f failFS) Open(n string) (File, error) {
	if f.openFail {
		return nil, errors.New("open failed")
	}
	return f.OSFS.Open(n)
}

func (f failFS) Stat(n string) (fs.FileInfo, error) {
	if f.statFail {
		return nil, errors.New("stat failed")
	}
	return f.OSFS.Stat(n)
}

func installPair(t *testing.T) (target, staged string) {
	t.Helper()
	dir := t.TempDir()
	target, staged = filepath.Join(dir, "zaslon"), filepath.Join(dir, "staged")
	if err := os.WriteFile(target, []byte("old"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("new"), 0o700); err != nil {
		t.Fatal(err)
	}
	return target, staged
}

func TestInstallerFaults(t *testing.T) {
	cfg, _ := DefaultConfig()
	tests := []struct {
		name   string
		fs     failFS
		goos   string
		rollOK bool
	}{
		{"stat", failFS{statFail: true}, "linux", true},
		{"chmod", failFS{chmodFail: true}, "linux", true},
		{"backup create", failFS{createFail: func(n string) bool { return strings.HasSuffix(n, ".bak") }}, "linux", true},
		{"backup open", failFS{openFail: true}, "linux", true},
		{"final rename linux", failFS{renameFail: func(o, _ string) bool { return strings.HasSuffix(o, "staged") }}, "linux", true},
		{"aside rename", failFS{renameFail: func(_, n string) bool { return strings.HasSuffix(n, ".bak") }}, "windows", true},
		{"final rename windows", failFS{renameFail: func(o, _ string) bool { return strings.HasSuffix(o, "staged") }}, "windows", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target, staged := installPair(t)
			_, err := Installer{FS: tc.fs, Cfg: cfg.Install, GOOS: tc.goos}.Replace(target, staged)
			if err == nil {
				t.Fatal("want error")
			}
			if b, _ := os.ReadFile(target); string(b) != "old" {
				t.Fatalf("target = %q", b)
			}
			if _, err := os.Stat(target + ".bak"); err == nil {
				t.Fatal("stray backup")
			}
		})
	}
}

func TestInstallerRollbackFailureIsReported(t *testing.T) {
	cfg, _ := DefaultConfig()
	target, staged := installPair(t)
	n := 0
	fsys := failFS{renameFail: func(string, string) bool { n++; return n >= 2 }}
	_, err := Installer{FS: fsys, Cfg: cfg.Install, GOOS: "windows"}.Replace(target, staged)
	var e *Error
	if err == nil || !strings.Contains(err.Error(), "rollback_failed") {
		t.Fatalf("err = %v %v", err, e)
	}
}

func TestInstalledRollbackFailure(t *testing.T) {
	cfg, _ := DefaultConfig()
	target, staged := installPair(t)
	done, err := Installer{FS: OSFS{}, Cfg: cfg.Install, GOOS: "linux"}.Replace(target, staged)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(done.Backup()); err != nil {
		t.Fatal(err)
	}
	if err := done.Rollback(); err == nil {
		t.Fatal("want error")
	}
}

func TestReplaceKeepsModeOfOldBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	cfg, _ := DefaultConfig()
	target, staged := installPair(t)
	if _, err := (Installer{FS: OSFS{}, Cfg: cfg.Install, GOOS: "linux"}).Replace(target, staged); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o750 {
		t.Fatalf("mode = %v", fi.Mode())
	}
}

func TestLockerErrors(t *testing.T) {
	dir := t.TempDir()
	l := locker{fs: OSFS{}, clock: &fakeClock{now: time.Now()}, stale: time.Minute}
	if _, err := l.acquire(filepath.Join(dir, "missing", "lock")); err == nil || errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v", err)
	}
	path := filepath.Join(dir, "lock")
	release, err := l.acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.acquire(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v", err)
	}
	release()
	if _, err := os.Stat(path); err == nil {
		t.Fatal("lock must be gone")
	}
}

func TestStageFaults(t *testing.T) {
	dir := t.TempDir()
	st := &stage{fs: failFS{createFail: func(string) bool { return true }}, dir: dir}
	if _, err := st.download(t.Context(), Asset{Name: "a"}, 10, nil); err == nil {
		t.Fatal("want error")
	}
	if _, err := st.extract(nil, "missing", "bin"); err == nil {
		t.Fatal("want error")
	}
	if _, err := newStage(OSFS{}, nil, filepath.Join(dir, "nope"), "x-*"); !errors.Is(err, ErrTargetNotWritable) {
		t.Fatalf("err = %v", err)
	}
	if _, err := readCapped(OSFS{}, filepath.Join(dir, "nope"), 10); err == nil {
		t.Fatal("want error")
	}
}

func TestPreflightErrors(t *testing.T) {
	u := Updater{FS: OSFS{}, Validator: SettingsValidator{}}
	if _, err := u.Preflight(filepath.Join(t.TempDir(), "nope"), ""); !errors.Is(err, ErrTargetUnsafe) {
		t.Fatalf("err = %v", err)
	}
	if _, err := u.Preflight("relative/zaslon", ""); !errors.Is(err, ErrTargetUnsafe) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewRequiresDependencies(t *testing.T) {
	cfg, _ := DefaultConfig()
	if _, err := New(cfg, Deps{}); err == nil {
		t.Fatal("want error")
	}
	bad := cfg
	bad.Repository = "x"
	if _, err := New(bad, Deps{}); err == nil {
		t.Fatal("want error")
	}
}

func TestCosignVerifier(t *testing.T) {
	cfg, _ := DefaultConfig()
	var calls [][]string
	version := "GitVersion:    v3.1.6\nGitCommit:     abc\n"
	runner := &fakeRunner{fn: func(_ string, args []string) ([]byte, error) {
		calls = append(calls, args)
		if args[0] == "version" {
			return []byte(version), nil
		}
		return []byte("Verified OK"), nil
	}}
	v := NewCosignVerifier(cfg, fakeFinder{path: "/opt/cosign"}, runner)
	if err := v.VerifySignature(t.Context(), "/s/checksums.txt", "/s/checksums.txt.sigstore.json"); err != nil {
		t.Fatal(err)
	}
	want := "verify-blob /s/checksums.txt --bundle /s/checksums.txt.sigstore.json --certificate-identity " +
		"https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main " +
		"--certificate-oidc-issuer https://token.actions.githubusercontent.com"
	if got := strings.Join(calls[1], " "); got != want {
		t.Fatalf("args = %q", got)
	}
	for _, old := range []string{"GitVersion:    v2.6.5\n", "no version here", ""} {
		version = old
		if err := v.VerifySignature(t.Context(), "f", "b"); !errors.Is(err, ErrSignatureUnavailable) {
			t.Errorf("version %q: err = %v", old, err)
		}
	}
	v.Finder = fakeFinder{}
	if err := v.VerifySignature(t.Context(), "f", "b"); !errors.Is(err, ErrSignatureUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestCosignVerifierFailureDetail(t *testing.T) {
	cfg, _ := DefaultConfig()
	long := strings.Repeat("e", 5000)
	for _, out := range []string{long, ""} {
		runner := &fakeRunner{fn: func(_ string, args []string) ([]byte, error) {
			if args[0] == "version" {
				return []byte("GitVersion: v3.0.0\n"), nil
			}
			return []byte(out), errors.New("exit status 1")
		}}
		err := NewCosignVerifier(cfg, fakeFinder{path: "/cosign"}, runner).VerifySignature(t.Context(), "f", "b")
		var e *Error
		if !errors.Is(err, ErrSignatureFailed) || !errors.As(err, &e) || len(e.Params[1]) > int(cfg.Limits.CommandOutputBytes) || e.Params[1] == "" {
			t.Fatalf("err = %v", err)
		}
	}
}
