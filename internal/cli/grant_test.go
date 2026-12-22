package cli

import (
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// grantHarness is a harness with a scope directory that exists in its file system.
func grantHarness(t *testing.T) (*harness, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	scope := filepath.Join(h.root, "work", "wt")
	h.fs.files[filepath.Join(scope, "p", "x")] = []byte("x")
	return h, scope
}

func (h *harness) grantsFile() string { return h.root + "/state/grants.json" }

func answers(lines ...string) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(strings.Join(lines, "\n") + "\n")), nil
	}
}

func TestGrantAddListRevoke(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	if code := h.run("grant", "add", "AGENTS.md", ".husky/*", "--under", scope, "--for", "2h"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("preview", h.out.String(), "Scope", "Globs", "AGENTS.md, .husky/*", "persistence.config-file-write", "selfprotect.guard-file-write", "2h, until 2026-12-01 14:00 UTC", "created", "zaslon grant revoke")
	file := string(h.fs.files[h.grantsFile()])
	h.mustContain("grants file", file, `"AGENTS.md"`, `".husky/*"`, `"expires": "2026-12-01T14:00:00Z"`)
	h.mustNotContain("grants file", file, `"forever"`)

	h.run("grant", "list")
	h.mustContain("list", h.out.String(), "globs: AGENTS.md, .husky/*", "relaxes: persistence.config-file-write", "expires 2026-12-01T14:00:00Z")
	id := between(t, file, `"id": "`, `"`)

	if code := h.run("grant", "revoke", "nope"); code != ExitFail {
		t.Errorf("revoke of an unknown id: exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "no grant has the id nope")
	if code := h.run("grant", "revoke", id); code != ExitOK {
		t.Fatalf("revoke: exit %d %s", code, h.errb)
	}
	h.run("grant", "list")
	h.mustContain("list after revoke", h.out.String(), "no grants in force")
}

func between(t *testing.T, s, from, to string) string {
	t.Helper()
	i := strings.Index(s, from)
	if i < 0 {
		t.Fatalf("%q not in %s", from, s)
	}
	rest := s[i+len(from):]
	end := strings.Index(rest, to)
	if end < 0 {
		t.Fatalf("%q not closed in %s", to, rest)
	}
	return rest[:end]
}

func TestGrantListPrunesExpired(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.run("grant", "add", "a.md", "--under", scope, "--for", "1h")
	h.env.Now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) }
	h.run("grant", "list")
	h.mustContain("list", h.out.String(), "no grants in force")
	h.mustNotContain("list", h.out.String(), "removed")
	// The ended grant stays in the file for the dashboard, until the retention is over.
	h.env.Now = func() time.Time { return time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC) }
	h.out.Reset()
	h.run("grant", "list")
	h.mustContain("list", h.out.String(), "no grants in force", "1 expired grant(s) removed")
}

func TestGrantRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  func(scope string) []string
		setup func(*harness)
		want  int
		err   string
	}{
		{"agent session", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s} }, func(h *harness) { h.vars["CLAUDECODE"] = "1" }, ExitFail, "agent"},
		{"no terminal", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s} }, func(h *harness) { h.env.Tty = nil }, ExitFail, "terminal"},
		{"person says no", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s} }, func(h *harness) { h.env.Tty = answers("n") }, ExitFail, "not confirmed"},
		{"no scope", func(string) []string { return []string{"grant", "add", "a.md"} }, nil, ExitUsage, "usage"},
		{"no glob", func(s string) []string { return []string{"grant", "add", "--under", s} }, nil, ExitUsage, "usage"},
		{"forever and for", func(s string) []string {
			return []string{"grant", "add", "a", "--under", s, "--forever", "--for", "1h"}
		}, nil, ExitUsage, "exclude each other"},
		{"missing scope", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s + "-nope"} }, nil, ExitFail, "not an existing directory"},
		{"relative scope", func(string) []string { return []string{"grant", "add", "a.md", "--under", "work"} }, nil, ExitFail, "must be an absolute path"},
		{"dot dot", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s + "/../wt"} }, nil, ExitFail, "must not contain .."},
		{"escaping glob", func(s string) []string { return []string{"grant", "add", "../a.md", "--under", s} }, nil, ExitFail, "must not contain .."},
		{"absolute glob", func(s string) []string { return []string{"grant", "add", "/etc/passwd", "--under", s} }, nil, ExitFail, "relative to the scope"},
		{"too long a lifetime", func(s string) []string { return []string{"grant", "add", "a.md", "--under", s, "--for", "200h"} }, nil, ExitFail, "use --forever"},
		{"unknown verb", func(string) []string { return []string{"grant", "frob"} }, nil, ExitUsage, "usage"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, scope := grantHarness(t)
			if tc.setup != nil {
				tc.setup(h)
			}
			if code := h.run(tc.args(scope)...); code != tc.want {
				t.Errorf("exit %d, want %d: %s", code, tc.want, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tc.err)
			if _, ok := h.fs.files[h.grantsFile()]; ok {
				t.Error("a grants file was written")
			}
		})
	}
}

func TestGrantRefusesTheHomeAndTheFilesOfTheGuard(t *testing.T) {
	t.Parallel()
	h, _ := grantHarness(t)
	for _, dir := range []string{
		h.env.Platform.Home,
		filepath.Dir(h.configFile()),
		filepath.Dir(h.env.Platform.Binary),
		h.root + "/state",
		filepath.Join(h.env.Platform.Home, ".claude"),
	} {
		h.fs.files[filepath.Join(dir, "x")] = []byte("x")
		h.env.Platform.Home = filepath.Join(h.root, "home")
		if code := h.run("grant", "add", "a.md", "--under", dir); code != ExitFail {
			t.Errorf("%s: exit %d", dir, code)
		}
		if _, ok := h.fs.files[h.grantsFile()]; ok {
			t.Errorf("%s: a grants file was written", dir)
		}
	}
}

func TestGrantForever(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tty  func() (io.ReadCloser, error)
		want int
		err  string
	}{
		{"both answers", nil, ExitOK, ""},
		{"no terminal", func() (io.ReadCloser, error) { return nil, io.ErrClosedPipe }, ExitFail, "needs a terminal"},
		{"second answer is a word", answers("y", "forever"), ExitFail, "not confirmed"},
		{"first answer no", answers("n"), ExitFail, "not confirmed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, scope := grantHarness(t)
			h.env.Tty = tc.tty
			if tc.tty == nil {
				h.env.Tty = answers("y", scope)
			}
			code := h.run("grant", "add", "a.md", "--under", scope, "--forever")
			if code != tc.want {
				t.Fatalf("exit %d, want %d: %s", code, tc.want, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tc.err)
			file, written := h.fs.files[h.grantsFile()]
			if written != (tc.want == ExitOK) {
				t.Errorf("written = %v", written)
			}
			if written {
				h.mustContain("grants file", string(file), `"forever": true`)
				h.mustNotContain("grants file", string(file), `"expires"`)
				h.run("grant", "list")
				h.mustContain("list", h.out.String(), "never expires")
			}
		})
	}
}

func TestGrantForeverNeedsTheTerminalEvenWithoutAnyFlagToSkipIt(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.env.Tty = nil
	h.stdin("y\n" + scope + "\n")
	if code := h.run("grant", "add", "a.md", "--under", scope, "--forever"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	if code := h.run("grant", "add", "a.md", "--under", scope, "--forever", "--yes"); code == ExitOK {
		t.Fatal("--yes was accepted")
	}
}

func TestDoctorWarnsAboutAGrantsFileItCannotTrust(t *testing.T) {
	t.Parallel()
	h, _ := grantHarness(t)
	h.fs.files[h.grantsFile()] = []byte("{")
	h.run("doctor")
	h.mustContain("doctor", h.out.String(), "Grants", "cannot be trusted", "no grant applies")
	h.run("grant", "list")
	h.mustContain("list", h.errb.String(), "cannot be trusted")
}

func TestGrantRevokeAndExtendTakeAUniqueIDPrefix(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.run("grant", "add", "AGENTS.md", "--under", scope, "--for", "2h")
	id := between(t, string(h.fs.files[h.grantsFile()]), `"id": "`, `"`)
	if len(id) != 16 {
		t.Fatalf("a new id has 16 characters, got %q", id)
	}
	h.out.Reset()
	if code := h.run("grant", "extend", id[:7], "--for", "1h"); code != ExitOK {
		t.Fatalf("extend by prefix: exit %d %s", code, h.errb)
	}
	h.mustContain("extend", h.out.String(), "grant "+id+" now ends 2026-12-01T15:00:00Z")
	if code := h.run("grant", "extend", id[:6], "--for", "1h"); code != ExitFail {
		t.Errorf("a 6 character prefix named a grant: exit %d", code)
	}
	if code := h.run("grant", "extend", id, "--for", "200h"); code != ExitFail {
		t.Errorf("an extension beyond 7 days from now: exit %d", code)
	}
	h.out.Reset()
	if code := h.run("grant", "revoke", id[:7]); code != ExitOK {
		t.Fatalf("revoke by prefix: exit %d %s", code, h.errb)
	}
	h.mustContain("revoke", h.out.String(), "grant "+id+" revoked")
}

func TestGrantExtendIsRefusedInAnAgentSessionAndForForever(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.run("grant", "add", "a.md", "--under", scope, "--for", "2h")
	id := between(t, string(h.fs.files[h.grantsFile()]), `"id": "`, `"`)
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("grant", "extend", id, "--for", "1h"); code != ExitFail {
		t.Errorf("agent session: exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "agent")
}

func TestGrantPreviewWarnsAboutBroadGlobs(t *testing.T) {
	t.Parallel()
	h, scope := grantHarness(t)
	h.run("grant", "add", "*.md", "--under", scope, "--for", "1h")
	h.mustContain("preview", h.out.String(), "Warning", "*.md name no file")
}
