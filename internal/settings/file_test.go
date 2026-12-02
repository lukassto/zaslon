package settings

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 1, 10, 15, 0, 0, time.UTC)

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// tempDir returns a temporary directory with symlinks resolved (on macOS
// /var is a link), because backups are written next to the resolved target.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPlanInstallApply(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	dir := tempDir(t)
	path := filepath.Join(dir, "settings.json")
	write(t, path, string(fixture(t, "basic_2space.json")), 0o640)

	plan, err := testMgr(t).PlanInstall(path, ScopeUser, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Changed || !strings.Contains(plan.Diff, "+      \"PreToolUse\"") && !strings.Contains(plan.Diff, "+    \"PreToolUse\"") {
		t.Errorf("diff missing the insertion:\n%s", plan.Diff)
	}
	if !strings.HasPrefix(plan.Diff, "--- ") || !strings.Contains(plan.Diff, "@@") {
		t.Errorf("not a unified diff:\n%s", plan.Diff)
	}
	// Nothing is written before Apply.
	if got, _ := os.ReadFile(path); string(got) != string(plan.Before) {
		t.Error("file changed before Apply")
	}
	backup, err := plan.Apply(fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if want := path + ".zaslon-backup-20261201T101500Z"; backup != want {
		t.Errorf("backup = %s, want %s", backup, want)
	}
	if got, _ := os.ReadFile(backup); string(got) != string(plan.Before) {
		t.Error("backup differs from the original")
	}
	if got, _ := os.ReadFile(path); string(got) != string(plan.After) {
		t.Error("file does not hold the planned content")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v, want 0640", info.Mode().Perm())
	}
	if info, _ := os.Stat(backup); info.Mode().Perm() != 0o640 {
		t.Errorf("backup mode = %v", info.Mode().Perm())
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".*zaslon-tmp-*")); len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}

	// Second run: nothing to do, no new backup.
	again, err := testMgr(t).PlanInstall(path, ScopeUser, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed || again.Diff != "" {
		t.Errorf("second plan must be a no-op, diff:\n%s", again.Diff)
	}
	if b, err := again.Apply(fixedNow); b != "" || err != nil {
		t.Errorf("no-op apply = %q, %v", b, err)
	}

	// Uninstall restores the original and keeps the mode.
	un, err := testMgr(t).PlanUninstall(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := un.Apply(fixedNow.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(fixture(t, "basic_2space.json")) {
		t.Errorf("uninstall did not restore:\n%s", got)
	}
}

func TestBackupNeverOverwrites(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	dir := tempDir(t)
	path := filepath.Join(dir, "settings.json")
	write(t, path, "{}\n", 0o600)
	existing := path + ".zaslon-backup-20261201T101500Z"
	write(t, existing, "precious", 0o600)
	plan, err := testMgr(t).PlanInstall(path, ScopeUser, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := plan.Apply(fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if backup != existing+"-1" {
		t.Errorf("backup = %s", backup)
	}
	if got, _ := os.ReadFile(existing); string(got) != "precious" {
		t.Error("earlier backup was overwritten")
	}
}

func TestApplyCreatesMissingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	path := filepath.Join(t.TempDir(), ".claude", "settings.local.json")
	plan, err := testMgr(t).PlanInstall(path, ScopeLocal, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Exists {
		t.Error("plan says the file exists")
	}
	backup, err := plan.Apply(fixedNow)
	if err != nil || backup != "" {
		t.Fatalf("apply = %q, %v", backup, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("new file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestSymlinkedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "settings.json")
	write(t, target, "{\n  \"model\": \"opus\"\n}\n", 0o644)
	link := filepath.Join(dir, "home", "settings.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	plan, err := testMgr(t).PlanInstall(link, ScopeUser, testOpts)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, _ := filepath.EvalSymlinks(target); plan.Target != resolved {
		t.Errorf("target = %s, want %s", plan.Target, resolved)
	}
	backup, err := plan.Apply(fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the symlink was replaced by a regular file (%v)", err)
	}
	if got, _ := os.ReadFile(target); !strings.Contains(string(got), "PreToolUse") {
		t.Error("the link target was not updated")
	}
	if filepath.Dir(backup) != filepath.Dir(plan.Target) {
		t.Errorf("backup %s is not next to the target", backup)
	}
}

func TestReadOnlyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	write(t, path, "{}\n", 0o444)
	_, err := testMgr(t).PlanInstall(path, ScopeUser, testOpts)
	if !errors.Is(err, ErrReadOnly) {
		t.Errorf("err = %v, want ErrReadOnly", err)
	}
	_, err = testMgr(t).PlanUninstall(path)
	if !errors.Is(err, ErrReadOnly) {
		t.Errorf("uninstall err = %v, want ErrReadOnly", err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o444 {
		t.Error("the mode of a read-only file must not change")
	}
}

func TestPlanErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	dir := t.TempDir()
	t.Run("directory", func(t *testing.T) {
		if _, err := testMgr(t).PlanInstall(dir, ScopeUser, testOpts); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		p := filepath.Join(dir, "bad.json")
		write(t, p, "{// c\n}", 0o600)
		if _, err := testMgr(t).PlanInstall(p, ScopeUser, testOpts); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
			t.Errorf("err = %v", err)
		}
		if _, err := testMgr(t).PlanUninstall(p); err == nil {
			// A file without our entries is returned unchanged, even if broken.
			t.Log("uninstall of broken file without entries is a no-op")
		}
	})
	t.Run("uninstall missing file", func(t *testing.T) {
		plan, err := testMgr(t).PlanUninstall(filepath.Join(dir, "none.json"))
		if err != nil || plan.Changed {
			t.Errorf("plan = %+v, err = %v", plan, err)
		}
	})
	t.Run("changed since plan", func(t *testing.T) {
		p := filepath.Join(dir, "race.json")
		write(t, p, "{}\n", 0o600)
		plan, err := testMgr(t).PlanInstall(p, ScopeUser, testOpts)
		if err != nil {
			t.Fatal(err)
		}
		write(t, p, "{\"model\":\"x\"}\n", 0o600)
		if _, err := plan.Apply(fixedNow); err == nil || !strings.Contains(err.Error(), "changed since") {
			t.Errorf("err = %v", err)
		}
		if got, _ := os.ReadFile(p); string(got) != "{\"model\":\"x\"}\n" {
			t.Error("a concurrent edit was overwritten")
		}
	})
	t.Run("unwritable directory", func(t *testing.T) {
		d := filepath.Join(dir, "ro")
		write(t, filepath.Join(d, "settings.json"), "{}\n", 0o600)
		plan, err := testMgr(t).PlanInstall(filepath.Join(d, "settings.json"), ScopeUser, testOpts)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d, 0o555); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(d, 0o755) //nolint:errcheck // cleanup only
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		if _, err := plan.Apply(fixedNow); err == nil {
			t.Error("expected an error for an unwritable directory")
		}
	})
}

func TestScopeNotes(t *testing.T) {
	for scope, want := range map[Scope]string{
		ScopeProject: "committed",
		ScopeLocal:   "agent can edit",
		ScopeUser:    "deny rule",
	} {
		notes := strings.Join(scopeNotesOf(scope, testOpts), "\n")
		if !strings.Contains(notes, want) {
			t.Errorf("%s notes lack %q: %s", scope, want, notes)
		}
	}
	if notes := scopeNotesOf(ScopeUser, Options{Binary: "/x/zaslon"}); !strings.Contains(strings.Join(notes, "\n"), "onFailure") {
		t.Error("missing onFailure note")
	}
}
