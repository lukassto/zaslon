package grant

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

type memFS struct{ files map[string][]byte }

func newMemFS() *memFS { return &memFS{files: map[string][]byte{}} }

func (m *memFS) ReadFile(name string) ([]byte, error) {
	b, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (m *memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.files[name] = data
	return nil
}

func mustConfig(t *testing.T) Config {
	t.Helper()
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var t0 = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func TestDefaultConfigIsValid(t *testing.T) {
	c := mustConfig(t)
	if _, ok := c.RuleByID("persistence.config-file-write"); !ok {
		t.Fatal("persistence.config-file-write is not on the list")
	}
}

func TestConfigRefusesWhatAGrantMayNeverRelax(t *testing.T) {
	base := func(rules string) string {
		return `file_name: g.json
id_length: 8
min_prefix: 7
max_active: 5
expiry: {default: 1h, min: 1m, max: 24h}
globs: {max: 4, max_bytes: 50}
never_prefixes: [secrets., network.]
rules:
` + rules
	}
	tests := []struct {
		name, rules, want string
	}{
		{"fine", "  - id: persistence.config-file-write\n", ""},
		{"secret rule", "  - id: secrets.read-env\n", "can never be relaxed"},
		{"network rule", "  - id: network.fetch-url-secret\n", "can never be relaxed"},
		{"guard rule without paths", "  - id: selfprotect.guard-state-write\n", "needs only_paths"},
		{"guard rule with paths", "  - id: selfprotect.guard-file-write\n    only_paths: [AGENTS.md]\n", ""},
		{"not an id", "  - id: whatever\n", "is not a rule id"},
		{"escaping only_paths", "  - id: selfprotect.guard-file-write\n    only_paths: ['../x']\n", "escape"},
		{"no rules", "  []\n", "at least one rule"},
	}
	for _, tc := range tests {
		_, err := ParseConfig([]byte(base(tc.rules)))
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if _, err := ParseConfig([]byte("file_name: g.json\nunknown: 1\n")); err == nil {
		t.Error("an unknown key was accepted")
	}
}

func TestInstructionFilesMatchTheSelfprotectPack(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "policy", "packs", "selfprotect.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)\n  instruction_files:\n(.*?)\n  shell_rc:`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("instruction_files not found in the selfprotect pack")
	}
	lines := strings.Split(string(m[1]), "\n")
	want := make([]string, 0, len(lines))
	for _, l := range lines {
		want = append(want, strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "-")), `"`))
	}
	r, _ := mustConfig(t).RuleByID("selfprotect.guard-file-write")
	if !slices.Equal(slices.Sorted(slices.Values(want)), slices.Sorted(slices.Values(r.OnlyPaths))) {
		t.Errorf("only_paths %v differ from instruction_files %v", r.OnlyPaths, want)
	}
}

func TestCheckGlobs(t *testing.T) {
	c := mustConfig(t)
	tests := []struct {
		name    string
		globs   []string
		want    []string
		failure string
	}{
		{"plain", []string{"AGENTS.md", ".husky/*"}, []string{"AGENTS.md", ".husky/*"}, ""},
		{"dot slash", []string{"./AGENTS.md"}, []string{"AGENTS.md"}, ""},
		{"none", nil, nil, GlobNone},
		{"empty", []string{" "}, nil, GlobEmpty},
		{"absolute", []string{"/etc/passwd"}, nil, GlobAbsolute},
		{"home", []string{"~/.zshrc"}, nil, GlobAbsolute},
		{"windows", []string{`a\b`}, nil, GlobAbsolute},
		{"escape", []string{"a/../../b"}, nil, GlobEscape},
		{"bad pattern", []string{"[x"}, nil, GlobSyntax},
		{"empty segment", []string{"a//b"}, nil, GlobSyntax},
		{"trailing slash", []string{"a/"}, nil, GlobSyntax},
		{"too long", []string{strings.Repeat("a", 500)}, nil, GlobLong},
		{"too many", slices.Repeat([]string{"a"}, 100), nil, GlobCount},
	}
	for _, tc := range tests {
		got, err := c.CheckGlobs(tc.globs, false)
		var ge *GlobError
		switch {
		case tc.failure == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.failure != "" && (!errors.As(err, &ge) || ge.Reason != tc.failure):
			t.Errorf("%s: err = %v, want reason %q", tc.name, err, tc.failure)
		case tc.failure == "" && !slices.Equal(got, tc.want):
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCoversMatchesBelowAnyDirectoryOfTheScope(t *testing.T) {
	g := Grant{Scope: Scope{Dir: "/work/wt", Real: "/private/work/wt"}, Globs: []string{"AGENTS.md", ".husky/*"}}
	tests := []struct {
		name  string
		forms []string
		only  []string
		fold  bool
		want  bool
	}{
		{"file in a project", []string{"/work/wt/proj/AGENTS.md"}, nil, false, true},
		{"file deeper", []string{"/work/wt/proj/sub/AGENTS.md"}, nil, false, true},
		{"husky hook", []string{"/work/wt/proj/.husky/pre-commit"}, nil, false, true},
		{"husky nested file is not a direct child", []string{"/work/wt/proj/.husky/_/x"}, nil, false, false},
		{"other file", []string{"/work/wt/proj/README.md"}, nil, false, false},
		{"directory of the scope itself", []string{"/work/wt"}, nil, false, false},
		{"outside the scope", []string{"/work/other/AGENTS.md"}, nil, false, false},
		{"sibling with the same prefix", []string{"/work/wt2/AGENTS.md"}, nil, false, false},
		{"real form inside", []string{"/work/wt/p/AGENTS.md", "/private/work/wt/p/AGENTS.md"}, nil, false, true},
		{"link out of the scope", []string{"/work/wt/p/AGENTS.md", "/home/u/.claude/CLAUDE.md"}, nil, false, false},
		{"relative form", []string{"AGENTS.md"}, nil, false, false},
		{"no forms", nil, nil, false, false},
		{"only paths hit", []string{"/work/wt/p/AGENTS.md"}, []string{"AGENTS.md"}, false, true},
		{"only paths miss", []string{"/work/wt/p/.husky/pre-commit"}, []string{"AGENTS.md"}, false, false},
		{"case differs", []string{"/work/wt/p/agents.md"}, nil, false, false},
		{"case folds", []string{"/work/wt/p/agents.md"}, nil, true, true},
		{"dot dot is cleaned before", []string{"/work/wt/p/../../x/AGENTS.md"}, nil, false, false},
	}
	for _, tc := range tests {
		if got := g.Covers(tc.forms, tc.only, tc.fold); got != tc.want {
			t.Errorf("%s: Covers = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDoubleStarGlob(t *testing.T) {
	g := Grant{Scope: Scope{Dir: "/w"}, Globs: []string{"docs/**", "**/a/**/b.md"}}
	for p, want := range map[string]bool{
		"/w/p/docs/x.md": true, "/w/p/docs/x/y/z": true, "/w/p/doc/x.md": false,
		"/w/a/b.md": true, "/w/q/a/m/n/b.md": true, "/w/q/a/b.txt": false,
	} {
		if got := g.Covers([]string{p}, nil, false); got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
	long := Grant{Scope: Scope{Dir: "/w"}, Globs: []string{strings.Repeat("**/a/", 30) + "z"}}
	if long.Covers([]string{"/w/" + strings.Repeat("a/", 200) + "y"}, nil, false) {
		t.Error("a long pattern matched a path that cannot match")
	}
}

func TestActiveWithFakeClock(t *testing.T) {
	g := Grant{Expires: t0.Add(time.Hour).Format(time.RFC3339)}
	tests := []struct {
		name string
		g    Grant
		at   time.Time
		want bool
	}{
		{"before", g, t0, true},
		{"at the expiry", g, t0.Add(time.Hour), false},
		{"after", g, t0.Add(2 * time.Hour), false},
		{"bad date", Grant{Expires: "tomorrow"}, t0, false},
		{"no date", Grant{}, t0, false},
		{"forever", Grant{Forever: true}, t0.Add(1000 * time.Hour), true},
		{"forever with a date is broken", Grant{Forever: true, Expires: g.Expires}, t0, false},
	}
	for _, tc := range tests {
		if got := tc.g.Active(tc.at); got != tc.want {
			t.Errorf("%s: Active = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func scopeEnv(dirs ...string) ScopeEnv {
	return ScopeEnv{
		Home:      "/home/u",
		IsDir:     func(p string) bool { return slices.Contains(dirs, p) },
		EvalLinks: func(p string) (string, error) { return strings.Replace(p, "/link", "/home/u/real", 1), nil },
		Protected: []string{"/home/u/.config/zaslon-x/config.yml", "/usr/local/bin/zaslon"},
	}
}

func TestResolveScope(t *testing.T) {
	c := mustConfig(t)
	env := scopeEnv("/home/u/work/wt", "/home/u/work", "/", "/home/u", "/home/u/.claude", "/home/u/.claude/x", "/home/u/.config",
		"/home/u/.config/zaslon-x", "/usr/local/bin", "/usr/local", "/link/wt", "/etc/claude-code", "/home")
	tests := []struct {
		name, raw, reason, dir, real string
	}{
		{"fine", "/home/u/work/wt", "", "/home/u/work/wt", ""},
		{"tilde", "~/work/wt", "", "/home/u/work/wt", ""},
		{"cleaned", "/home/u/work//wt/", "", "/home/u/work/wt", ""},
		{"link is resolved", "/link/wt", "", "/link/wt", "/home/u/real/wt"},
		{"empty", "", ScopeEmpty, "", ""},
		{"relative", "work/wt", ScopeRelative, "", ""},
		{"dot dot", "/home/u/work/../.claude", ScopeEscape, "", ""},
		{"missing", "/home/u/nope", ScopeMissing, "", ""},
		{"root", "/", ScopeRoot, "", ""},
		{"home", "/home/u", ScopeHome, "", ""},
		{"parent of home", "/home", ScopeHome, "", ""},
		{"claude dir", "/home/u/.claude", ScopeProtected, "", ""},
		{"inside the claude dir", "/home/u/.claude/x", ScopeProtected, "", ""},
		{"holds the zaslon config", "/home/u/.config", ScopeProtected, "", ""},
		{"zaslon config dir", "/home/u/.config/zaslon-x", ScopeProtected, "", ""},
		{"holds the binary", "/usr/local/bin", ScopeProtected, "", ""},
		{"managed settings", "/etc/claude-code", ScopeProtected, "", ""},
	}
	for _, tc := range tests {
		s, err := c.ResolveScope(tc.raw, env)
		var se *ScopeError
		switch {
		case tc.reason == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.reason != "" && (!errors.As(err, &se) || se.Reason != tc.reason):
			t.Errorf("%s: err = %v, want reason %q", tc.name, err, tc.reason)
		case tc.reason == "" && (s.Dir != tc.dir || s.Real != tc.real):
			t.Errorf("%s: scope %+v, want %s %s", tc.name, s, tc.dir, tc.real)
		}
	}
}

func TestResolveScopeRefusesALinkIntoAProtectedPlace(t *testing.T) {
	c := mustConfig(t)
	env := scopeEnv("/home/u/work/wt")
	env.EvalLinks = func(string) (string, error) { return "/home/u/.claude", nil }
	if _, err := c.ResolveScope("/home/u/work/wt", env); err == nil {
		t.Fatal("a scope that links into ~/.claude was accepted")
	}
}

func TestStoreAddListRevokePrune(t *testing.T) {
	c := mustConfig(t)
	m := newMemFS()
	st := Open(m, "/state/grants.json", c)
	if list, err := st.List(); err != nil || len(list) != 0 {
		t.Fatalf("empty store: %v %v", list, err)
	}
	g, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"AGENTS.md"}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if g.Expires != t0.Add(2*time.Hour).Format(time.RFC3339) || g.Forever || len(g.ID) != c.IDLength {
		t.Errorf("unexpected grant %+v", g)
	}
	if !slices.Equal(g.Rules, c.RuleIDs()) {
		t.Errorf("rules %v", g.Rules)
	}
	forever, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"x"}, Forever: true}, t0)
	if err != nil || forever.Expires != "" || !forever.Forever {
		t.Fatalf("forever grant: %+v %v", forever, err)
	}
	list, err := st.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v %v", list, err)
	}
	// An expired grant stays for display, then it goes.
	if n, err := st.Prune(t0.Add(3 * time.Hour)); err != nil || n != 0 {
		t.Fatalf("prune inside the retention: %d %v", n, err)
	}
	if n, err := st.Prune(t0.Add(30 * 24 * time.Hour)); err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if _, err := st.Revoke("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoke of an unknown id: %v", err)
	}
	if _, err := st.Revoke(forever.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.List(); len(list) != 0 {
		t.Errorf("list after revoke: %v", list)
	}
}

func TestStoreBounds(t *testing.T) {
	c := mustConfig(t)
	st := Open(newMemFS(), "/g.json", c)
	for _, ttl := range []time.Duration{time.Second, 8 * 24 * time.Hour} {
		var ee *ExpiryError
		if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"a"}, TTL: ttl}, t0); !errors.As(err, &ee) {
			t.Errorf("ttl %s: err = %v", ttl, err)
		}
	}
	if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"../a"}}, t0); err == nil {
		t.Error("an escaping glob was stored")
	}
	if _, err := st.Add(New{Scope: Scope{Dir: "w"}, Globs: []string{"a"}}, t0); err == nil {
		t.Error("a relative scope was stored")
	}
	for i := range c.MaxActive {
		if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"f" + string(rune('a'+i))}}, t0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"more"}}, t0); !errors.Is(err, ErrFull) {
		t.Errorf("a full store: %v", err)
	}
	// Expired grants make room.
	if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"more"}}, t0.Add(3*time.Hour)); err != nil {
		t.Errorf("after expiry: %v", err)
	}
}

func TestExpiredGrantsAreKeptForDisplayWithinTheRetention(t *testing.T) {
	c := mustConfig(t)
	c.Retain = Retain{ExpiredFor: 24 * time.Hour, ExpiredMax: 2}
	st := Open(newMemFS(), "/g.json", c)
	for i, name := range []string{"a", "b", "c"} {
		if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{name}, TTL: time.Hour}, t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	later := t0.Add(3 * time.Hour)
	if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"new"}}, later); err != nil {
		t.Fatal(err)
	}
	list, _ := st.List()
	if len(list) != 3 {
		t.Fatalf("want the newest 2 expired and the new one, got %d: %+v", len(list), list)
	}
	for _, g := range list {
		if g.Globs[0] == "a" {
			t.Errorf("the oldest expired grant stayed: %+v", g)
		}
		if g.Globs[0] != "new" && g.Active(later) {
			t.Errorf("expired grant counts as active: %+v", g)
		}
	}
	if n, _ := st.Prune(t0.Add(40 * time.Hour)); n != 3 {
		t.Errorf("past the retention: pruned %d, want 3", n)
	}
}

func TestIdPrefixResolution(t *testing.T) {
	c := mustConfig(t)
	st := Open(newMemFS(), "/g.json", c)
	g, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"AGENTS.md"}}, t0)
	if err != nil || len(g.ID) != 16 {
		t.Fatalf("new ids are 16 characters: %q %v", g.ID, err)
	}
	list, _ := st.List()
	if i, err := st.Resolve(list, g.ID[:7]); err != nil || i != 0 {
		t.Errorf("7 character prefix: %d %v", i, err)
	}
	if _, err := st.Resolve(list, g.ID[:6]); !errors.Is(err, ErrNotFound) {
		t.Errorf("a prefix below the minimum named a grant: %v", err)
	}
	if _, err := st.Resolve(list, "ffffffff"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	twin := g
	twin.ID = g.ID[:7] + "zzzzzzzzz"
	if _, err := st.Resolve([]Grant{g, twin}, g.ID[:7]); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("shared prefix must be ambiguous: %v", err)
	}
	if _, err := st.Revoke(g.ID[:7]); err != nil {
		t.Errorf("revoke by prefix: %v", err)
	}
}

func TestExtend(t *testing.T) {
	c := mustConfig(t)
	st := Open(newMemFS(), "/g.json", c)
	g, _ := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"a"}, TTL: 2 * time.Hour}, t0)
	forever, _ := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"f"}, Forever: true}, t0)
	if _, err := st.Extend(forever.ID, time.Hour, t0); !errors.Is(err, ErrForever) {
		t.Errorf("forever: %v", err)
	}
	got, err := st.Extend(g.ID, 2*time.Hour, t0.Add(time.Hour))
	if err != nil || got.ID != g.ID || got.Expires != t0.Add(4*time.Hour).Format(time.RFC3339) {
		t.Fatalf("extend from the current end: %+v %v", got, err)
	}
	if _, err := st.List(); err != nil {
		t.Errorf("an extended grant must stay sound: %v", err)
	}
	_, err = st.Extend(g.ID[:7], 30*24*time.Hour-1, t0.Add(time.Hour))
	var ee *ExpiryError
	if !errors.As(err, &ee) {
		t.Errorf("an add beyond the maximum is refused: %v", err)
	}
	got, err = st.Extend(g.ID, 7*24*time.Hour, t0.Add(time.Hour))
	if want := t0.Add(time.Hour + 7*24*time.Hour).Format(time.RFC3339); err != nil || got.Expires != want {
		t.Errorf("capped at 7 d from now: %+v %v want %s", got, err, want)
	}
	if _, err := st.Extend(g.ID, time.Hour, t0.Add(time.Hour)); !errors.Is(err, ErrAtLimit) {
		t.Errorf("at the limit: %v", err)
	}
	if _, err := st.Extend(g.ID, time.Hour, t0.Add(30*24*time.Hour)); !errors.Is(err, ErrExpired) {
		t.Errorf("expired: %v", err)
	}
}

func TestOldEightCharacterIdsStayValid(t *testing.T) {
	c := mustConfig(t)
	m := newMemFS()
	st := Open(m, "/g.json", c)
	g, _ := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"a"}}, t0)
	m.files["/g.json"] = []byte(strings.Replace(string(m.files["/g.json"]), g.ID, g.ID[:8], 1))
	if list, err := st.List(); err != nil || len(list) != 1 || list[0].ID != g.ID[:8] {
		t.Errorf("legacy id: %v %v", list, err)
	}
	m.files["/g.json"] = []byte(strings.Replace(string(m.files["/g.json"]), g.ID[:8], g.ID[:6], 1))
	if _, err := st.List(); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a 6 character id must be refused: %v", err)
	}
}

func TestIsBroad(t *testing.T) {
	tests := map[string]bool{
		"*": true, "**": true, "*.md": true, "**/*.md": true, "**/*": true, ".*": true,
		"AGENTS.md": false, ".husky/*": false, "lint*.yml": false, ".github/workflows/*": false, "src/*.md": false, "**/AGENTS.md": false,
	}
	for glob, want := range tests {
		if got := IsBroad(glob); got != want {
			t.Errorf("IsBroad(%q) = %v, want %v", glob, got, want)
		}
	}
	if got := BroadGlobs([]string{"AGENTS.md", "*.md", "**"}); len(got) != 2 {
		t.Errorf("BroadGlobs = %v", got)
	}
}

func TestTamperedFileCountsAsNoGrants(t *testing.T) {
	c := mustConfig(t)
	m := newMemFS()
	st := Open(m, "/g.json", c)
	if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"AGENTS.md"}}, t0); err != nil {
		t.Fatal(err)
	}
	good := string(m.files["/g.json"])
	tests := map[string]string{
		"garbage":           "{",
		"another scope":     strings.Replace(good, `"/w"`, `"/"`, 1),
		"wider glob":        strings.Replace(good, "AGENTS.md", "**", 1),
		"unknown field":     strings.Replace(good, `"v": 1`, `"v": 1, "extra": true`, 1),
		"newer version":     strings.Replace(good, `"v": 1`, `"v": 9`, 1),
		"version zero":      strings.Replace(good, `"v": 1`, `"v": 0`, 1),
		"forever smuggled":  strings.Replace(good, `"created"`, `"forever": true, "created"`, 1),
		"empty id":          regexp.MustCompile(`"id": "[0-9a-f]+"`).ReplaceAllString(good, `"id": ""`),
		"two documents":     good + good,
		"a rule added":      strings.Replace(good, "persistence.config-file-write", "secrets.read-env", 1),
		"expiry in the far": regexp.MustCompile(`"expires": "[^"]+"`).ReplaceAllString(good, `"expires": "2999-01-01T00:00:00Z"`),
	}
	for name, doc := range tests {
		m.files["/g.json"] = []byte(doc)
		if list, err := st.List(); err == nil || len(list) != 0 || !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: list = %v, err = %v, want ErrCorrupt", name, list, err)
		}
		if _, err := st.Add(New{Scope: Scope{Dir: "/w"}, Globs: []string{"x"}}, t0); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: a write over a corrupt file: %v", name, err)
		}
	}
}

func TestMatchUsesTheConfigurationNow(t *testing.T) {
	c := mustConfig(t)
	g := Grant{
		Scope: Scope{Dir: "/w"}, Globs: []string{"AGENTS.md", ".husky/*"},
		Rules:   []string{"persistence.config-file-write", "selfprotect.guard-file-write", "secrets.read-env"},
		Expires: t0.Add(time.Hour).Format(time.RFC3339),
	}
	list := []Grant{g}
	tests := []struct {
		name, rule, path string
		at               time.Time
		want             bool
	}{
		{"husky under the config rule", "persistence.config-file-write", "/w/p/.husky/pre-commit", t0, true},
		{"instruction file under the guard rule", "selfprotect.guard-file-write", "/w/p/AGENTS.md", t0, true},
		{"a husky file under the guard rule", "selfprotect.guard-file-write", "/w/p/.husky/pre-commit", t0, false},
		{"a rule on the grant but not on the list", "secrets.read-env", "/w/p/AGENTS.md", t0, false},
		{"a rule on neither", "git.force-push", "/w/p/AGENTS.md", t0, false},
		{"expired", "persistence.config-file-write", "/w/p/.husky/pre-commit", t0.Add(time.Hour), false},
	}
	for _, tc := range tests {
		_, got := c.Match(list, tc.rule, []string{tc.path}, false, tc.at)
		if got != tc.want {
			t.Errorf("%s: Match = %v, want %v", tc.name, got, tc.want)
		}
	}
}
