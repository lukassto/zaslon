package audit

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInvalidConfigIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"max field", func(c *Config) { c.Limits.MaxField = 0 }, "limits.max_field"},
		{"max preview", func(c *Config) { c.Limits.MaxPreview = -1 }, "limits.max_preview"},
		{"max line", func(c *Config) { c.Limits.MaxLine = 0 }, "limits.max_line"},
		{"tail window", func(c *Config) { c.Limits.TailWindow = 0 }, "limits.tail_window"},
		{"window above line", func(c *Config) { c.Limits.TailWindow = c.Limits.MaxLine + 1 }, "must not exceed"},
		{"session bytes low", func(c *Config) { c.Limits.SessionHashBytes = 0 }, "session_hash_bytes"},
		{"session bytes high", func(c *Config) { c.Limits.SessionHashBytes = 33 }, "session_hash_bytes"},
		{"genesis length", func(c *Config) { c.Genesis.Length = 63 }, "genesis"},
		{"genesis fill", func(c *Config) { c.Genesis.Fill = "g" }, "genesis"},
		{"genesis fill long", func(c *Config) { c.Genesis.Fill = "00" }, "genesis"},
		{"default name", func(c *Config) { c.Files.DefaultName = "a/b" }, "files.default_name"},
		{"lock suffix", func(c *Config) { c.Files.LockSuffix = "" }, "files.lock_suffix"},
		{"env var", func(c *Config) { c.Env.FileVar = "" }, "env.file_var"},
		{"dir mode", func(c *Config) { c.Files.DirMode = 0 }, "files.dir_mode"},
		{"file mode type bits", func(c *Config) { c.Files.FileMode = fs.ModeDir | 0o600 }, "files.file_mode"},
		{"lock wait", func(c *Config) { c.Locks.Wait = 0 }, "locks.wait"},
		{"time layout", func(c *Config) { c.TimeLayout = "" }, "time_layout"},
		{"layout without a date", func(c *Config) { c.TimeLayout = "15:04" }, "time_layout"},
		{"stamp layout", func(c *Config) { c.Rotation.StampLayout = "" }, "rotation.stamp_layout"},
		{"rotation size", func(c *Config) { c.Rotation.MaxBytes = 0 }, "rotation.max_bytes"},
		{"rotation collisions", func(c *Config) { c.Rotation.MaxCollisions = 0 }, "rotation.max_collisions"},
		{"rotation event", func(c *Config) { c.Rotation.Event = "" }, "rotation.event"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := defaults
			tt.mutate(&cfg)
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate = %v, want it to mention %q", err, tt.want)
			}
			if _, err := New(filepath.Join(t.TempDir(), "a.jsonl"), cfg, SystemDeps(cfg)); err == nil {
				t.Error("New must refuse an invalid configuration")
			}
		})
	}
}

func TestParseConfigRejectsUnknownFieldsAndSyntax(t *testing.T) {
	if _, err := ParseConfig([]byte("limits:\n  bogus: 1\n")); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("an unknown field must be an error, got %v", err)
	}
	if _, err := ParseConfig([]byte("limits: [")); err == nil {
		t.Error("broken YAML must be an error")
	}
	if _, err := ParseConfig(nil); err == nil {
		t.Error("an empty document must fail validation")
	}
}

func TestCustomLimitsApply(t *testing.T) {
	cfg := defaults
	cfg.Limits.MaxField = 5
	cfg.Limits.MaxPreview = 3
	cfg.Limits.SessionHashBytes = 4
	p := filepath.Join(t.TempDir(), "a.jsonl")
	l, err := New(p, cfg, SystemDeps(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Entry{Event: "123456789", Preview: "abcdef", Session: "s"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	for _, want := range []string{`"event":"12345"`, `"preview":"abc"`, `"session":"` + hashSession("s", 4) + `"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("entry lacks %s: %s", want, raw)
		}
	}
	if rep, err := l.Verify(); err != nil || !rep.OK || rep.Entries != 1 {
		t.Errorf("Verify = %+v, %v", rep, err)
	}
}

func TestRotateDefaultOnlyRotatesLargeLogs(t *testing.T) {
	cfg := defaults
	cfg.Rotation.MaxBytes = 4000
	l, err := New(filepath.Join(t.TempDir(), "a.jsonl"), cfg, SystemDeps(cfg))
	if err != nil {
		t.Fatal(err)
	}
	appendN(t, l, 1)
	if err := l.RotateDefault(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(l.path + ".2*"); len(m) != 0 {
		t.Errorf("a small log was rotated: %v", m)
	}
	appendN(t, l, 20)
	if err := l.RotateDefault(); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(l.path + ".2*"); len(m) != 1 {
		t.Errorf("rotated files = %v", m)
	}
}

// failFS makes single file system operations fail.
type failFS struct {
	FS
	open, mkdir, openLog, lstat, create, link, rename error
}

func pick(inj error, f func() error) error {
	if inj != nil {
		return inj
	}
	return f()
}

func (f failFS) Open(name string) (io.ReadCloser, error) {
	if f.open != nil {
		return nil, f.open
	}
	return f.FS.Open(name)
}

func (f failFS) MkdirAll(dir string, perm fs.FileMode) error {
	return pick(f.mkdir, func() error { return f.FS.MkdirAll(dir, perm) })
}

func (f failFS) OpenLog(name string, perm fs.FileMode) (File, error) {
	if f.openLog != nil {
		return nil, f.openLog
	}
	return f.FS.OpenLog(name, perm)
}

func (f failFS) Lstat(name string) (fs.FileInfo, error) {
	if f.lstat != nil {
		return nil, f.lstat
	}
	return f.FS.Lstat(name)
}

func (f failFS) CreateExclusive(name string, data []byte, perm fs.FileMode) error {
	return pick(f.create, func() error { return f.FS.CreateExclusive(name, data, perm) })
}

func (f failFS) Link(o, n string) error {
	return pick(f.link, func() error { return f.FS.Link(o, n) })
}

func (f failFS) Rename(o, n string) error {
	return pick(f.rename, func() error { return f.FS.Rename(o, n) })
}

func TestFilesystemFailuresSurface(t *testing.T) {
	boom := errors.New("boom")
	cfg := defaults
	base := SystemDeps(cfg)
	with := func(f failFS) Deps {
		f.FS = base.FS
		d := base
		d.FS = f
		return d
	}
	dir := t.TempDir()
	if _, err := New(filepath.Join(dir, "a", "l"), cfg, with(failFS{mkdir: boom})); !errors.Is(err, boom) {
		t.Errorf("mkdir: %v", err)
	}
	if _, err := New(filepath.Join(dir, "b", "l"), cfg, with(failFS{lstat: boom})); !errors.Is(err, boom) {
		t.Errorf("lstat: %v", err)
	}
	if _, err := New(filepath.Join(dir, "c", "l"), cfg, with(failFS{openLog: boom})); !errors.Is(err, boom) {
		t.Errorf("open log: %v", err)
	}
	if _, err := New("", cfg, base); err == nil {
		t.Error("an empty path must be refused")
	}
	if _, err := (Config{}).VerifyFile(sysFS{}, "x"); err == nil {
		t.Log("an unvalidated configuration reads nothing, this only checks it does not panic")
	}
	if _, err := cfg.VerifyFile(failFS{FS: base.FS, open: boom}, "x"); !errors.Is(err, boom) {
		t.Errorf("verify open: %v", err)
	}

	p := filepath.Join(dir, "r", "audit.jsonl")
	l, err := New(p, cfg, base)
	if err != nil {
		t.Fatal(err)
	}
	appendN(t, l, 3)
	for name, f := range map[string]failFS{
		"create": {create: boom}, "rename": {rename: boom}, "link": {link: boom}, "stat": {lstat: boom}, "open": {openLog: boom},
	} {
		l.deps = with(f)
		if err := l.Rotate(1); !errors.Is(err, boom) {
			t.Errorf("rotate with failing %s: %v", name, err)
		}
	}
}

func TestRotateGivesUpAfterTooManyCollisions(t *testing.T) {
	cfg := defaults
	cfg.Rotation.MaxCollisions = 2
	base := SystemDeps(cfg)
	l, err := New(filepath.Join(t.TempDir(), "audit.jsonl"), cfg, base)
	if err != nil {
		t.Fatal(err)
	}
	l.deps.Clock = clockFunc(func() time.Time { return time.Date(2026, 12, 1, 1, 2, 3, 0, time.UTC) })
	appendN(t, l, 3)
	for range 2 {
		if err := l.Rotate(1); err != nil {
			t.Fatal(err)
		}
		appendN(t, l, 3)
	}
	if err := l.Rotate(1); err == nil || !strings.Contains(err.Error(), "too many rotations") {
		t.Errorf("err = %v", err)
	}
}

func BenchmarkColdLoadConfig(b *testing.B) {
	for range b.N {
		if _, err := DefaultConfig(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHashSession(b *testing.B) {
	for range b.N {
		_ = HashSession("session-id")
	}
}
