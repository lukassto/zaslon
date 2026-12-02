package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUnifiedDiff(t *testing.T) {
	tests := []struct {
		name, a, b, want string
	}{
		{"equal", "a\n", "a\n", ""},
		{"add line", "a\nb\n", "a\nx\nb\n", "--- A\n+++ B\n@@ -1,2 +1,3 @@\n a\n+x\n b\n"},
		{"remove line", "a\nx\nb\n", "a\nb\n", "--- A\n+++ B\n@@ -1,3 +1,2 @@\n a\n-x\n b\n"},
		{"change", "a\nx\nb\n", "a\ny\nb\n", "--- A\n+++ B\n@@ -1,3 +1,3 @@\n a\n-x\n+y\n b\n"},
		{"from empty", "", "a\n", "--- A\n+++ B\n@@ -0,0 +1 @@\n+a\n"},
		{"no newline", "a", "a\nb", "--- A\n+++ B\n@@ -1 +1,2 @@\n-a\n\\ No newline at end of file\n+a\n+b\n\\ No newline at end of file\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UnifiedDiff("A", "B", []byte(tt.a), []byte(tt.b)); got != tt.want {
				t.Errorf("got:\n%q\nwant:\n%q", got, tt.want)
			}
		})
	}
}

func TestUnifiedDiffSeparateHunks(t *testing.T) {
	a := make([]string, 0, 40)
	for i := range 40 {
		a = append(a, string(rune('A'+i%26))+"line")
	}
	b := append([]string(nil), a...)
	b[2] = "changed-early"
	b[35] = "changed-late"
	got := UnifiedDiff("A", "B", []byte(strings.Join(a, "\n")+"\n"), []byte(strings.Join(b, "\n")+"\n"))
	if n := strings.Count(got, "@@ -"); n != 2 {
		t.Errorf("hunks = %d, want 2:\n%s", n, got)
	}
}

func TestUnifiedDiffHuge(t *testing.T) {
	a := strings.Repeat("a\n", 3000) + "x\n"
	b := strings.Repeat("b\n", 3000) + "x\n"
	got := UnifiedDiff("A", "B", []byte(a), []byte(b))
	if !strings.Contains(got, "-a\n") || !strings.Contains(got, "+b\n") {
		t.Error("fallback diff is missing the changes")
	}
}

func TestLocations(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	if got := UserFile("/home/u", ""); got != "/home/u/.claude/settings.json" {
		t.Error(got)
	}
	if got := UserFile("/home/u", "/cfg"); got != "/cfg/settings.json" {
		t.Error(got)
	}
	if got := ProjectFile("/p"); got != "/p/.claude/settings.json" {
		t.Error(got)
	}
	if got := LocalFile("/p"); got != "/p/.claude/settings.local.json" {
		t.Error(got)
	}
	for goos, want := range map[string]string{
		"darwin":  "/Library/Application Support/ClaudeCode",
		"linux":   "/etc/claude-code",
		"windows": `C:\Program Files\ClaudeCode`,
		"plan9":   "",
	} {
		if got := ManagedDir(goos); got != want {
			t.Errorf("%s: %q", goos, got)
		}
	}
}

// memFS adapts fstest.MapFS to ReadFS. Paths are stored without the leading
// slash.
type memFS struct {
	fstest.MapFS
	errs map[string]error
}

func (m memFS) key(p string) string { return strings.TrimPrefix(p, "/") }

func (m memFS) ReadFile(p string) ([]byte, error) {
	if err := m.errs[p]; err != nil {
		return nil, err
	}
	return m.MapFS.ReadFile(m.key(p))
}

func (m memFS) ReadDir(p string) ([]fs.DirEntry, error) {
	if err := m.errs[p]; err != nil {
		return nil, err
	}
	return m.MapFS.ReadDir(m.key(p))
}
func (m memFS) Stat(p string) (fs.FileInfo, error)  { return m.MapFS.Stat(m.key(p)) }
func (m memFS) Lstat(p string) (fs.FileInfo, error) { return m.MapFS.Stat(m.key(p)) }

func TestLoadSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	m := memFS{MapFS: fstest.MapFS{
		"home/u/.claude/settings.json":              {Data: []byte(`{"a":1}`)},
		"proj/.claude/settings.local.json":          {Data: []byte(`{}`)},
		"etc/managed-settings.json":                 {Data: []byte(`{"m":1}`)},
		"etc/managed-settings.d/20-b.json":          {Data: []byte(`{}`)},
		"etc/managed-settings.d/10-a.json":          {Data: []byte(`{}`)},
		"etc/managed-settings.d/.hidden.json":       {Data: []byte(`{}`)},
		"etc/managed-settings.d/notes.txt":          {Data: []byte(`x`)},
		"etc/managed-settings.d/sub/30-nested.json": {Data: []byte(`{}`)},
		"etc/managed-settings.d/40-empty.json":      {Data: []byte(``)},
	}, errs: map[string]error{"/proj/.claude/settings.json": os.ErrPermission}}
	got := LoadSources(m, "/home/u", "", "/proj", "/etc")
	summary := make([]string, 0, len(got))
	for _, s := range got {
		state := "missing"
		switch {
		case s.Err != nil:
			state = "error"
		case s.Exists():
			state = "ok"
		}
		summary = append(summary, string(s.Scope)+" "+s.Path+" "+state)
	}
	want := []string{
		"user /home/u/.claude/settings.json ok",
		"project /proj/.claude/settings.json error",
		"local /proj/.claude/settings.local.json ok",
		"managed /etc/managed-settings.json ok",
		"managed /etc/managed-settings.d/10-a.json ok",
		"managed /etc/managed-settings.d/20-b.json ok",
		"managed /etc/managed-settings.d/40-empty.json ok",
	}
	if strings.Join(summary, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(summary, "\n"), strings.Join(want, "\n"))
	}
	if got := LoadSources(m, "", "", "", ""); len(got) != 0 {
		t.Errorf("no inputs gave %d sources", len(got))
	}
	m.errs["/etc/managed-settings.d"] = os.ErrPermission
	var dirErr bool
	for _, s := range LoadSources(m, "", "", "", "/etc") {
		dirErr = dirErr || (s.Err != nil && strings.HasSuffix(s.Path, "managed-settings.d"))
	}
	if !dirErr {
		t.Error("an unreadable drop-in directory must be reported")
	}
}

func TestInspect(t *testing.T) {
	s, err := Inspect([]byte(`{"disableAllHooks":true,"allowManagedHooksOnly":false,"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"/z/zaslon hook pre","onFailure":"block","timeout":3},{"type":"http","url":"x"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.DisableAllHooks == nil || !*s.DisableAllHooks || s.AllowManagedHooksOnly == nil || *s.AllowManagedHooksOnly {
		t.Errorf("switches: %+v", s)
	}
	if len(s.Hooks) != 2 || !s.Hooks[0].Own || s.Hooks[1].Own || s.Hooks[0].Arg != "pre" {
		t.Errorf("hooks: %+v", s.Hooks)
	}
	if _, err := Inspect(nil); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{`[`, `{"disableAllHooks":"yes"}`, `{"allowManagedHooksOnly":1}`, `{"hooks":[]}`} {
		if _, err := Inspect([]byte(bad)); err == nil {
			t.Errorf("%s: expected an error", bad)
		}
	}
}

func TestValidateBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin", "zaslon")
	write(t, bin, "#!/bin/sh\n", 0o755)
	if err := os.Chmod(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := testMgr(t).ValidateBinary(bin, proj); err != nil {
		t.Errorf("good binary rejected: %v", err)
	}
	tests := []struct {
		name  string
		setup func() string
		proj  string
		want  string
	}{
		{"relative", func() string { return "zaslon" }, proj, "not an absolute"},
		{"missing", func() string { return filepath.Join(root, "nope") }, proj, "no such file"},
		{"not executable", func() string {
			p := filepath.Join(root, "bin", "plain")
			write(t, p, "x", 0o644)
			return p
		}, proj, "not an executable"},
		{"world writable file", func() string {
			p := filepath.Join(root, "bin", "ww")
			write(t, p, "x", 0o777)
			return p
		}, proj, "writable by group or others"},
		{"group writable dir", func() string {
			d := filepath.Join(root, "gw")
			write(t, filepath.Join(d, "zaslon"), "x", 0o755)
			if err := os.Chmod(d, 0o775); err != nil {
				t.Fatal(err)
			}
			return filepath.Join(d, "zaslon")
		}, proj, "directory"},
		{"inside project", func() string {
			p := filepath.Join(proj, "tools", "zaslon")
			write(t, p, "x", 0o755)
			return p
		}, proj, "inside the project"},
		{"symlink into project", func() string {
			l := filepath.Join(root, "bin", "link")
			if err := os.Symlink(filepath.Join(proj, "tools", "zaslon"), l); err != nil {
				t.Fatal(err)
			}
			return l
		}, proj, "inside the project"},
		{"directory", func() string { return filepath.Join(root, "bin") }, proj, "not an executable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testMgr(t).ValidateBinary(tt.setup(), tt.proj)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	if err := testMgr(t).ValidateBinary(bin, ""); err != nil {
		t.Errorf("no project dir must skip that check: %v", err)
	}
	_ = errors.New
}

func TestBinaryInside(t *testing.T) {
	tests := []struct {
		path, dir string
		want      bool
	}{
		{"/p/a/b", "/p", true},
		{"/p", "/p", true},
		{"/pp/a", "/p", false},
		{"/q/a", "/p", false},
		{"/p/a", "", false},
	}
	for _, tt := range tests {
		if got := BinaryInside(tt.path, tt.dir); got != tt.want {
			t.Errorf("%s in %s = %v", tt.path, tt.dir, got)
		}
	}
}

// Claude Code matches keys case-sensitively, Go's struct decoding does not.
func TestInspectKeysAreCaseSensitive(t *testing.T) {
	s, err := Inspect([]byte(`{"hooks":{"PreToolUse":[{"hooks":[{"TYPE":"command","Command":"/z/zaslon hook pre"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range s.Hooks {
		if h.Own || h.Command != "" {
			t.Errorf("a wrongly cased key was accepted: %+v", h)
		}
	}
}
