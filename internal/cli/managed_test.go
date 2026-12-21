package cli

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/osfs"
)

const managedDirLinux = "/etc/claude-code"

// rootedFS is the real file system with the system directory of the managed
// settings moved below a temporary root, so the tests can write "system"
// files without any rights.
type rootedFS struct {
	osfs.FS
	root string
}

func (r rootedFS) at(p string) string {
	if rest, ok := strings.CutPrefix(p, managedDirLinux); ok {
		return filepath.Join(r.root, "system", rest)
	}
	return p
}

func (r rootedFS) ReadFile(p string) ([]byte, error)       { return r.FS.ReadFile(r.at(p)) }
func (r rootedFS) ReadDir(p string) ([]fs.DirEntry, error) { return r.FS.ReadDir(r.at(p)) }
func (r rootedFS) Stat(p string) (fs.FileInfo, error)      { return r.FS.Stat(r.at(p)) }
func (r rootedFS) Lstat(p string) (fs.FileInfo, error)     { return r.FS.Lstat(r.at(p)) }
func (r rootedFS) MkdirAll(p string, m fs.FileMode) error  { return r.FS.MkdirAll(r.at(p), m) }
func (r rootedFS) CanWrite(p string) error                 { return r.FS.CanWrite(r.at(p)) }
func (r rootedFS) WriteFile(p string, d []byte, m fs.FileMode) error {
	return r.FS.WriteFile(r.at(p), d, m)
}

func (r rootedFS) WriteFileExcl(p string, d []byte, m fs.FileMode) error {
	return r.FS.WriteFileExcl(r.at(p), d, m)
}

func (r rootedFS) EvalSymlinks(p string) (string, error) {
	if _, err := r.FS.EvalSymlinks(r.at(p)); err != nil {
		return "", err
	}
	return p, nil
}

func (h *harness) managedTarget() string {
	return filepath.Join(h.root, "system", "managed-settings.d", "50-zaslon.json")
}

// systemHarness is a harness whose managed settings directory is writable.
func systemHarness(t *testing.T, tty string) *harness {
	t.Helper()
	h := newHarness(t)
	h.env.SettingsFS = rootedFS{root: h.root}
	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(tty)), nil }
	return h
}

func TestManagedDryRunAlwaysWorks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := newHarness(t) // the real /etc/claude-code, not writable
	if code := h.run("init", "--scope", "managed", "--dry-run"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Target file: /etc/claude-code/managed-settings.d/50-zaslon.json", "+++", "Dry run", "drop-in directory", "system policy file")
	// Even an agent session may look.
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("init", "--scope", "managed", "--dry-run"); code != 0 {
		t.Errorf("dry run under an agent: %d", code)
	}
}

func TestManagedWithoutRightsPrintsAdminInstructions(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the expected text names the Linux managed directory")
	}
	h := newHarness(t)
	if _, err := os.Stat(managedDirLinux); err == nil {
		t.Skip("the system directory exists on this machine")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	if code := h.run("init", "--scope", "managed", "--yes"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "cannot write /etc/claude-code/managed-settings.d/50-zaslon.json",
		"never uses sudo", "administrator", "mode -rw-r--r--", "hook pre", "----- end -----")
	h.mustNotContain("stdout", h.out.String(), "Hooks added")
}

func TestManagedInstallAndUninstall(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a Linux platform, whose mode bit checks fail on NTFS")
	}
	h := systemHarness(t, "y\n")
	if code := h.run("init", "--scope", "managed"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "Target file:", "Write the system policy file", "Hooks added")
	got := readFile(t, h.managedTarget())
	h.mustContain("managed file", got, h.env.Platform.Binary+" hook pre", `"onFailure": "block"`)
	if info, _ := os.Stat(h.managedTarget()); info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, the host must be able to read it", info.Mode().Perm())
	}
	if info, _ := os.Stat(filepath.Dir(h.managedTarget())); info.Mode().Perm() != 0o755 {
		t.Errorf("directory mode %v", info.Mode().Perm())
	}
	// Again: nothing to do.
	if code := h.run("init", "--scope", "managed"); code != 0 {
		t.Fatal(code)
	}
	h.mustContain("stdout", h.out.String(), "already has the Zaslon hooks")

	h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("yes\n")), nil }
	if code := h.run("uninstall", "--scope", "managed"); code != 0 {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	if strings.Contains(readFile(t, h.managedTarget()), "hook pre") {
		t.Error("hooks are still in the managed file")
	}
	backups, _ := filepath.Glob(h.managedTarget() + ".zaslon-backup-*")
	if len(backups) != 1 {
		t.Errorf("backups %v", backups)
	}
}

func TestManagedConfirmationComesFromTheTerminal(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	tests := []struct {
		name  string
		setup func(*harness)
		want  string
	}{
		{"declined", func(h *harness) {
			h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
		}, "Aborted"},
		{"no terminal", func(h *harness) { h.env.Tty = nil }, "(/dev/tty)"},
		{"terminal fails", func(h *harness) {
			h.env.Tty = func() (io.ReadCloser, error) { return nil, errors.New("no tty") }
		}, "(/dev/tty)"},
		{"stdin does not count", func(h *harness) {
			h.env.Tty = nil
			h.env.Platform.StdinTTY = true
			h.stdin("y\n")
		}, "(/dev/tty)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := systemHarness(t, "")
			tt.setup(h)
			if code := h.run("init", "--scope", "managed", "--yes"); code != ExitFail {
				t.Fatalf("exit %d", code)
			}
			h.mustContain("stderr", h.errb.String(), tt.want)
			if fileExists(h.managedTarget()) {
				t.Error("written without a confirmation from the terminal")
			}
		})
	}
}

func TestManagedRefusesAnAgent(t *testing.T) {
	t.Parallel()
	for _, cmd := range []string{"init", "uninstall"} {
		h := systemHarness(t, "y\n")
		h.vars["CLAUDECODE"] = "1"
		if code := h.run(cmd, "--scope", "managed"); code != ExitFail {
			t.Errorf("%s: exit %d", cmd, code)
		}
		h.mustContain("stderr", h.errb.String(), "CLAUDECODE")
		if fileExists(h.managedTarget()) {
			t.Errorf("%s: an agent wrote the system policy", cmd)
		}
	}
	// The same protection covers the other scopes.
	h := newHarness(t)
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("init", "--yes"); code != ExitFail || fileExists(h.userSettings()) {
		t.Errorf("init under an agent: %d", code)
	}
}

func TestManagedUnknownPlatform(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.Platform.GOOS = "plan9"
	for _, cmd := range []string{"init", "uninstall"} {
		if code := h.run(cmd, "--scope", "managed", "--dry-run"); code != ExitUsage {
			t.Errorf("%s: exit %d", cmd, code)
		}
		h.mustContain("stderr", h.errb.String(), "no managed settings location is known for plan9")
	}
}
