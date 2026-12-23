package grant

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCheckShapePattern(t *testing.T) {
	c := mustConfig(t)
	tests := []struct {
		pattern string
		want    string // the reason of the refusal, or "" for fine
	}{
		{"Bash journalctl -u nginx", ""},
		{"Bash journalctl -u <arg> --no-pager", ""},
		{"Bash   journalctl   -u  <arg>", ""},
		{"Bash rsync -av <path> <path>", ""},
		{"Bash curl --max-time=<value> <url:example.org>", ""},
		{"Bash kubectl get pods <flag>", ""},
		{"", PatternEmpty},
		{"   ", PatternEmpty},
		{"journalctl -u x", PatternShape},
		{"Bash", PatternShape},
		{"Bash <script>", PatternMeta},
		{"Bash ./deploy.sh", PatternShape},
		{"Bash Journalctl", PatternShape},
		{"Bash ls; rm -rf x", PatternMeta},
		{"Bash ls && rm x", PatternMeta},
		{"Bash ls | tail", PatternMeta},
		{"Bash ls > out", PatternMeta},
		{"Bash echo $HOME", PatternMeta},
		{"Bash echo $(id)", PatternMeta},
		{"Bash echo `id`", PatternMeta},
		{"Bash ls *", PatternMeta},
		{"Bash ls ~", PatternMeta},
		{"Bash ls 'a b'", PatternMeta},
		{"Bash ls \"a\"", PatternMeta},
		{"Bash ls\nrm x", ""}, // a newline is only whitespace here: "rm" and "x" are words of ls, never a second command
		{"Bash ls <other>", PatternMeta},
		{"Bash ls --x=<arg>", PatternMeta},
		{"Bash ls --x=value", PatternShape},
		{"Bash ls <url:EXAMPLE>", PatternMeta},
		{"Bash ssh host <arg>", PatternCarrier},
		{"Bash sudo systemctl restart nginx", PatternCarrier},
		{"Bash find . -name x", PatternCarrier},
		{"Bash docker run <arg>", PatternCarrier},
		{"Bash kubectl exec <arg>", PatternCarrier},
		{"Bash tool -c <arg>", PatternCarrier},
		{"Bash tool --exec=<value>", PatternCarrier},
		{"Bash " + strings.Repeat("a", 300), PatternLong},
	}
	for _, tc := range tests {
		got, err := c.CheckShapePattern(tc.pattern)
		var pe *PatternError
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: %v", tc.pattern, err)
		case tc.want != "" && (!errors.As(err, &pe) || pe.Reason != tc.want):
			t.Errorf("%q: err = %v, want reason %s (got %q)", tc.pattern, err, tc.want, got)
		}
	}
}

func TestCheckExactCommand(t *testing.T) {
	c := mustConfig(t)
	if got, err := c.CheckExactCommand("  ssh host 'sudo journalctl -u x'  "); err != nil || got != "ssh host 'sudo journalctl -u x'" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "  ", "a\x00b", "a\x1bb", strings.Repeat("x", 300)} {
		var pe *PatternError
		if _, err := c.CheckExactCommand(bad); !errors.As(err, &pe) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestPatternExample(t *testing.T) {
	c := mustConfig(t)
	got := c.PatternExample("Bash curl --max-time=<value> <url:example.org> <arg> <path> <flag>")
	if got != "curl --max-time=value https://example.org/ name some/path --flag" {
		t.Errorf("example = %q", got)
	}
}

func commandStore(t *testing.T) (*Store, *memFS) {
	t.Helper()
	m := newMemFS()
	return Open(m, "/state/grants.json", mustConfig(t)), m
}

var cmdNew = NewCommand{Project: Scope{Dir: "/work/proj"}, Pattern: "Bash journalctl -u nginx", Rule: "network.remote-copy"}

func TestCommandGrantStoreRoundTrip(t *testing.T) {
	st, m := commandStore(t)
	g, err := st.AddCommand(cmdNew, t0)
	if err != nil {
		t.Fatal(err)
	}
	if !g.IsCommand() || g.Expires != t0.Add(2*time.Hour).Format(time.RFC3339) || len(g.ID) != 8 || g.Forever {
		t.Errorf("grant %+v", g)
	}
	file := string(m.files["/state/grants.json"])
	for _, want := range []string{`"kind": "command"`, `"pattern": "Bash journalctl -u nginx"`, `"globs": []`, `"network.remote-copy"`} {
		if !strings.Contains(file, want) {
			t.Errorf("file lacks %s:\n%s", want, file)
		}
	}
	list, err := st.List()
	if err != nil || len(list) != 1 || list[0].ID != g.ID {
		t.Fatalf("list = %v, %v", list, err)
	}
	forever, err := st.AddCommand(NewCommand{Project: Scope{Dir: "/work/proj"}, Pattern: "ssh host uptime", Exact: true, Rule: "network.remote-copy", Forever: true}, t0)
	if err != nil || !forever.Forever || forever.Expires != "" || !forever.Exact {
		t.Fatalf("forever grant: %+v %v", forever, err)
	}
	if _, err := st.Revoke(g.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := st.Prune(t0.Add(100 * time.Hour)); err != nil || n != 0 {
		t.Errorf("prune of a forever grant: %d %v", n, err)
	}
}

func TestCommandGrantStoreRefuses(t *testing.T) {
	c := mustConfig(t)
	tests := []struct {
		name string
		mod  func(*NewCommand)
		want func(error) bool
	}{
		{"metacharacter", func(n *NewCommand) { n.Pattern = "Bash ls; rm" }, func(e error) bool { var p *PatternError; return errors.As(e, &p) }},
		{"carrier", func(n *NewCommand) { n.Pattern = "Bash sudo <arg>" }, func(e error) bool { var p *PatternError; return errors.As(e, &p) }},
		{"relative project", func(n *NewCommand) { n.Project.Dir = "proj" }, func(e error) bool { var p *ScopeError; return errors.As(e, &p) }},
		{"bad rule", func(n *NewCommand) { n.Rule = "whatever" }, func(e error) bool { return e != nil }},
		{"too short a lifetime", func(n *NewCommand) { n.TTL = time.Second }, func(e error) bool { var p *ExpiryError; return errors.As(e, &p) }},
		{"above the maximum", func(n *NewCommand) { n.TTL = c.Command.Expiry.Max + time.Hour }, func(e error) bool { var p *ExpiryError; return errors.As(e, &p) }},
	}
	for _, tc := range tests {
		st, m := commandStore(t)
		n := cmdNew
		tc.mod(&n)
		if _, err := st.AddCommand(n, t0); err == nil || !tc.want(err) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if len(m.files) != 0 {
			t.Errorf("%s: a file was written", tc.name)
		}
	}
	st, _ := commandStore(t)
	for i := range c.MaxActive {
		n := cmdNew
		n.Pattern = "Bash journalctl -u svc" + string(rune('a'+i))
		if _, err := st.AddCommand(n, t0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.AddCommand(cmdNew, t0); !errors.Is(err, ErrFull) {
		t.Errorf("a full store: %v", err)
	}
}

func TestTamperedCommandGrantCountsAsNoGrants(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"other pattern":    func(s string) string { return strings.Replace(s, "-u nginx", "-u sshd", 1) },
		"other rule":       func(s string) string { return strings.Replace(s, "network.remote-copy", "network.upload-file", 1) },
		"other project":    func(s string) string { return strings.Replace(s, "/work/proj", "/work/other", 1) },
		"exact turned on":  func(s string) string { return strings.Replace(s, `"pattern"`, `"exact": true, "pattern"`, 1) },
		"kind removed":     func(s string) string { return strings.Replace(s, `"kind": "command",`, "", 1) },
		"globs added":      func(s string) string { return strings.Replace(s, `"globs": []`, `"globs": ["x"]`, 1) },
		"pattern unclean":  func(s string) string { return strings.Replace(s, "journalctl -u", "journalctl  -u", 1) },
		"forever injected": func(s string) string { return strings.Replace(s, `"expires"`, `"forever": true, "expires"`, 1) },
	} {
		st, m := commandStore(t)
		if _, err := st.AddCommand(cmdNew, t0); err != nil {
			t.Fatal(err)
		}
		m.files["/state/grants.json"] = []byte(edit(string(m.files["/state/grants.json"])))
		if list, err := st.List(); !errors.Is(err, ErrCorrupt) || list != nil {
			t.Errorf("%s: list = %v, err = %v", name, list, err)
		}
	}
}

func TestOlderFilesStillLoadAndPathGrantsKeepTheirIDs(t *testing.T) {
	c := mustConfig(t)
	g := Grant{Scope: Scope{Dir: "/w"}, Globs: []string{"AGENTS.md"}, Rules: c.RuleIDs(), Created: t0.Format(time.RFC3339), Expires: t0.Add(time.Hour).Format(time.RFC3339)}
	g.ID = makeID(g, c.IDLength)
	old := `{"v": 1, "grants": [{"id": "` + g.ID + `", "scope": {"dir": "/w"}, "globs": ["AGENTS.md"], "rules": ["persistence.config-file-write", "selfprotect.guard-file-write"], "created": "` + g.Created + `", "expires": "` + g.Expires + `"}]}`
	m := newMemFS()
	m.files["/g.json"] = []byte(old)
	list, err := Open(m, "/g.json", c).List()
	if err != nil || len(list) != 1 || list[0].IsCommand() {
		t.Fatalf("an older file: %v %v", list, err)
	}
	// A path grant that claims a pattern is refused.
	forged := strings.Replace(old, `"globs"`, `"pattern": "x", "globs"`, 1)
	m.files["/g.json"] = []byte(forged)
	if _, err := Open(m, "/g.json", c).List(); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a path grant with a pattern: %v", err)
	}
}

func TestMatchCommand(t *testing.T) {
	c := mustConfig(t)
	st, _ := commandStore(t)
	g, err := st.AddCommand(cmdNew, t0)
	if err != nil {
		t.Fatal(err)
	}
	exact, err := st.AddCommand(NewCommand{Project: Scope{Dir: "/work/proj", Real: "/real/proj"}, Pattern: "ssh host uptime", Exact: true, Rule: "network.remote-copy"}, t0)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := st.List()
	q := CommandQuery{Rule: "network.remote-copy", Project: "/work/proj", Command: "journalctl -u nginx", Shape: "Bash journalctl -u nginx"}
	now := t0.Add(time.Minute)
	if got, ok := c.MatchCommand(list, q, now); !ok || got.ID != g.ID {
		t.Fatalf("shape match: %v %v", got, ok)
	}
	exactQ := CommandQuery{Rule: "network.remote-copy", Project: "/real/proj", Command: " ssh host uptime\n"}
	if got, ok := c.MatchCommand(list, exactQ, now); !ok || got.ID != exact.ID {
		t.Fatalf("exact match through the real path: %v %v", got, ok)
	}
	misses := map[string]func(*CommandQuery){
		"other rule":    func(q *CommandQuery) { q.Rule = "network.upload-file" },
		"no rule":       func(q *CommandQuery) { q.Rule = "" },
		"other project": func(q *CommandQuery) { q.Project = "/work/proj2" },
		"relative":      func(q *CommandQuery) { q.Project = "proj" },
		"other shape":   func(q *CommandQuery) { q.Shape = "Bash journalctl -u sshd" },
		"no shape":      func(q *CommandQuery) { q.Shape = "" },
		"exact differs": func(q *CommandQuery) { q.Command, q.Shape = "ssh host uptime -a", "" },
	}
	for name, mod := range misses {
		qq := q
		mod(&qq)
		if _, ok := c.MatchCommand(list, qq, now); ok {
			t.Errorf("%s matched", name)
		}
	}
	if _, ok := c.MatchCommand(list, q, t0.Add(3*time.Hour)); ok {
		t.Error("an expired grant matched")
	}
	// A path grant never matches a command, and a command grant never covers a write.
	pathOnly := []Grant{{ID: "x", Scope: Scope{Dir: "/work/proj"}, Globs: []string{"a"}, Rules: []string{"network.remote-copy"}, Forever: true, Pattern: ""}}
	if _, ok := c.MatchCommand(pathOnly, q, now); ok {
		t.Error("a path grant matched a command")
	}
	if _, ok := c.Match(list, "network.remote-copy", []string{"/work/proj/a"}, false, now); ok {
		t.Error("a command grant covered a write")
	}
}
