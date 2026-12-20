package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestOversizedDownload(t *testing.T) {
	f := newFixture(t, linux)
	f.cfg.Limits.ArchiveBytes = 16
	if _, err := f.run("--yes"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if f.targetContent() != oldBinary || len(f.leftovers()) != 0 {
		t.Fatal("target touched or leftovers")
	}
}

func TestOversizedChecksums(t *testing.T) {
	f := newFixture(t, linux)
	f.cfg.Limits.ChecksumsBytes = 10
	if _, err := f.run("--yes"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

func TestRedirectToPlainHTTPIsRefused(t *testing.T) {
	f := newFixture(t, linux)
	f.redirect[f.archiveName()] = "http://127.0.0.1/evil"
	if _, err := f.run("--yes"); !errors.Is(err, ErrInsecureURL) {
		t.Fatalf("err = %v", err)
	}
	if f.targetContent() != oldBinary {
		t.Fatal("target changed")
	}
}

func TestRedirectToOtherHostIsRefused(t *testing.T) {
	f := newFixture(t, linux)
	f.redirect[f.archiveName()] = "https://evil.example/archive"
	if _, err := f.run("--yes"); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestRedirectWithinAllowedHostWorks(t *testing.T) {
	f := newFixture(t, linux)
	name := f.archiveName()
	f.files["moved"] = f.files[name]
	f.redirect[name] = f.srv.URL + "/dl/moved"
	if _, err := f.run("--yes"); err != nil {
		t.Fatal(err)
	}
}

func TestRedirectLoop(t *testing.T) {
	f := newFixture(t, linux)
	name := f.archiveName()
	f.redirect[name] = f.srv.URL + "/dl/" + name
	if _, err := f.run("--yes"); !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPErrorStatus(t *testing.T) {
	f := newFixture(t, linux)
	f.status[f.archiveName()] = 500
	if _, err := f.run("--yes"); !errors.Is(err, ErrHTTPStatus) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnwritableTargetDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	f := newFixture(t, linux)
	dir := filepath.Dir(f.target)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if _, err := f.run("--yes"); !errors.Is(err, ErrTargetNotWritable) {
		t.Fatalf("err = %v", err)
	}
}

func TestConcurrentUpdateIsLocked(t *testing.T) {
	f := newFixture(t, linux)
	lock := f.target + ".update.lock"
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.clock.now = time.Now() // a fresh lock
	if _, err := f.run("--yes"); !errors.Is(err, ErrLocked) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("a foreign lock must stay")
	}
	if f.targetContent() != oldBinary {
		t.Fatal("target changed")
	}
}

func TestStaleLockIsTakenOver(t *testing.T) {
	f := newFixture(t, linux)
	lock := f.target + ".update.lock"
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f.clock.now = time.Now().Add(time.Hour)
	if _, err := f.run("--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lock); !os.IsNotExist(err) {
		t.Fatal("lock must be released")
	}
}

func TestDryRun(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run("--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Dry run") || strings.Contains(out, "Fixes things.") {
		t.Fatalf("out = %s", out)
	}
	if len(f.prompter.asked) != 0 || len(f.runner.calls) != 0 || f.targetContent() != oldBinary || len(f.leftovers()) != 0 {
		t.Fatal("dry run must not ask, run, or write")
	}
}

func TestQuestionDefaultsToYes(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.prompter.asked) != 1 || !strings.Contains(f.prompter.asked[0], "[Y/n]") || !f.prompter.defaults[0] || strings.Contains(out, "Fixes things.") {
		t.Fatalf("asked = %v defaults = %v\n%s", f.prompter.asked, f.prompter.defaults, out)
	}
}

func TestReleaseNotesCannotInjectEscapes(t *testing.T) {
	f := newFixture(t, linux)
	f.notes = "### Features\n\n* ok\x1b[2J\x1b]0;pwned\x07 \u202egnp.exe"
	out, err := f.run("--notes")
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out, "\x1b\x07\u202e") {
		t.Fatalf("control characters reached the terminal: %q", out)
	}
}

func TestCheckOnly(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run("--check")
	if err != nil || !strings.Contains(out, "newer release is available: 1.2.0") {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if len(f.runner.calls) != 0 || len(f.prompter.asked) != 0 {
		t.Fatal("check must be read only")
	}
}

func TestUpToDateAndForce(t *testing.T) {
	f := newFixture(t, linux)
	f.version = "1.0.0"
	f.publish()
	out, err := f.run("--yes")
	if err != nil || !strings.Contains(out, "latest release") || f.targetContent() != oldBinary {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if _, err := f.run("--yes", "--force"); err != nil || f.targetContent() != newBinary {
		t.Fatalf("force: %v", err)
	}
}

func TestForcedDowngradeAndPinnedVersion(t *testing.T) {
	f := newFixture(t, linux)
	f.version = "0.5.0"
	f.publish()
	if _, err := f.run("--yes", "--version", "v0.5.0"); !errors.Is(err, ErrDowngrade) {
		t.Fatalf("err = %v", err)
	}
	if _, err := f.run("--yes", "--version", "0.5.0", "--force"); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestPinnedVersionMismatch(t *testing.T) {
	f := newFixture(t, linux)
	f.tagReply = "v9.9.9"
	if _, err := f.run("--yes", "--version", "1.2.0", "--force"); !errors.Is(err, ErrBadRelease) {
		t.Fatalf("err = %v", err)
	}
}

func TestUnknownCurrentVersion(t *testing.T) {
	f := newFixture(t, linux)
	d := f.deps()
	d.CurrentVersion = "dev"
	c, err := New(f.cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Run(t.Context(), []string{"--yes"}, &out); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("err = %v", err)
	}
	if err := c.Run(t.Context(), []string{"--yes", "--force"}, &out); err != nil {
		t.Fatalf("forced: %v", err)
	}
}

func TestTargetInsideProjectRefused(t *testing.T) {
	f := newFixture(t, linux)
	d := f.deps()
	d.ProjectDir = f.dir
	c, err := New(f.cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Run(t.Context(), []string{"--yes"}, &out); !errors.Is(err, ErrTargetUnsafe) {
		t.Fatalf("err = %v", err)
	}
}

func TestWorldWritableTargetRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX permission bits")
	}
	f := newFixture(t, linux)
	for _, p := range []string{f.target, filepath.Dir(f.target)} {
		mode := os.FileMode(0o777)
		old, _ := os.Stat(p)
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := f.run("--yes"); !errors.Is(err, ErrTargetUnsafe) {
			t.Fatalf("%s: err = %v", p, err)
		}
		if err := os.Chmod(p, old.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSymlinkedTargetKeepsTheLink(t *testing.T) {
	f := newFixture(t, linux)
	link := filepath.Join(f.dir, "link")
	if err := os.Symlink(f.target, link); err != nil {
		t.Fatal(err)
	}
	d := f.deps()
	d.Target = link
	c, err := New(f.cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Run(t.Context(), []string{"--yes"}, &out); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 || f.targetContent() != newBinary {
		t.Fatal("link must survive and the real file be replaced")
	}
}

func TestTokenOnlyGoesToTheAPIHost(t *testing.T) {
	f := newFixture(t, linux)
	f.env["GITHUB_TOKEN"] = "secret-token-value"
	out, err := f.run("--yes")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "secret-token-value") {
		t.Fatal("token printed")
	}
	// One test host serves API and downloads here. TestTokenNotSentToDownloadHost
	// covers the split.
	seen := 0
	for _, a := range f.tokens {
		if a == "Bearer secret-token-value" {
			seen++
		}
	}
	if seen == 0 {
		t.Fatal("token was not sent to the API host")
	}
}

func TestHelp(t *testing.T) {
	f := newFixture(t, linux)
	out, err := f.run("-h")
	if err != nil || !strings.Contains(out, "--skip-attestation") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}
