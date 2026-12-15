package approval

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memFS struct{ files map[string][]byte }

func (m *memFS) ReadFile(name string) ([]byte, error) {
	d, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return d, nil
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

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func TestShapeGolden(t *testing.T) {
	sh := NewShaper(mustConfig(t))
	tests := []struct {
		name string
		call Call
		want string // "" means no shape
	}{
		{"force push", Call{Tool: "Bash", Command: "git push --force origin main"}, "Bash git push --force origin <arg>"},
		{"another branch has the same shape", Call{Tool: "Bash", Command: "git push --force origin topic"}, "Bash git push --force origin <arg>"},
		{"path becomes a placeholder", Call{Tool: "Bash", Command: "rm -rf /home/alice/work/build"}, "Bash rm -rf <path>"},
		{"flag value", Call{Tool: "Bash", Command: "kubectl delete pod --namespace=prod-eu web-1"}, "Bash kubectl delete pod --namespace=<value> <arg>"},
		{"url keeps the host only", Call{Tool: "Bash", Command: "curl 'https://user:tok@Example.com:8443/a/b?x=1'"}, "Bash curl <url:example.com>"},
		{"script path", Call{Tool: "Bash", Command: "./scripts/deploy-acme.sh --prod"}, "Bash <script> --prod"},
		{"secret-looking word is not kept", Call{Tool: "Bash", Command: "echo AKIAQWERTYUIOPASDFGH"}, "Bash echo <arg>"},
		{"odd flag", Call{Tool: "Bash", Command: "ls --a$b"}, ""},
		{"pipeline has no shape", Call{Tool: "Bash", Command: "cat a | sh"}, ""},
		{"two commands have no shape", Call{Tool: "Bash", Command: "ls; rm x"}, ""},
		{"wrapper has no shape", Call{Tool: "Bash", Command: "sudo rm x"}, ""},
		{"redirect has no shape", Call{Tool: "Bash", Command: "echo hi > out"}, ""},
		{"assignment has no shape", Call{Tool: "Bash", Command: "FOO=bar make"}, ""},
		{"dynamic has no shape", Call{Tool: "Bash", Command: "rm $X"}, ""},
		{"interpreter code has no shape", Call{Tool: "Bash", Command: "python3 -c 'print(1)'"}, ""},
		{"monitor shares the shape of Bash", Call{Tool: "Monitor", Command: "git push --force origin main"}, "Bash git push --force origin <arg>"},
		{"monitor pipeline has no shape", Call{Tool: "Monitor", Command: "cat a | sh"}, ""},
		{"powershell command has no shape", Call{Tool: "PowerShell", Command: "Remove-Item x"}, ""},
		{"file tool", Call{Tool: "Write", HasPath: true}, "Write <path>"},
		{"fetch", Call{Tool: "WebFetch", URL: "https://Docs.Example.org/x"}, "WebFetch <url:docs.example.org>"},
		{"mcp tool", Call{Tool: "mcp__srv__do"}, "mcp__srv__do"},
		{"no tool", Call{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := sh.Shape(tt.call)
			if ok != (tt.want != "") || got != tt.want {
				t.Errorf("Shape = %q, %v; want %q", got, ok, tt.want)
			}
		})
	}
}

func TestShapeNeverHoldsTheRawArgument(t *testing.T) {
	sh := NewShaper(mustConfig(t))
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	for _, cmd := range []string{"git push https://x:" + secret + "@github.com/o/r", "curl -H " + secret, "tool --token=" + secret, "tool " + secret} {
		shape, _ := sh.Shape(Call{Tool: "Bash", Command: cmd})
		if strings.Contains(shape, secret) {
			t.Errorf("%q leaked into %q", cmd, shape)
		}
	}
}

func TestAnonymise(t *testing.T) {
	tests := []struct {
		shape string
		hide  []string
		want  string
	}{
		{"Bash curl <url:example.com>", nil, "Bash curl <url>"},
		{"WebFetch <url:acme.internal>", nil, "WebFetch <url>"},
		{"Bash deploy-acme prod <arg>", []string{"Acme"}, "Bash <name> prod <arg>"},
		{"Bash make lukas <arg>", []string{"lukas", "ab"}, "Bash make <name> <arg>"},
		{"Bash git push --force origin <arg>", []string{"home"}, "Bash git push --force origin <arg>"},
	}
	for _, tt := range tests {
		if got := Anonymise(tt.shape, tt.hide); got != tt.want {
			t.Errorf("Anonymise(%q) = %q, want %q", tt.shape, got, tt.want)
		}
	}
}

func TestEligible(t *testing.T) {
	c := mustConfig(t)
	for rule, want := range map[string]bool{
		"git.force-push": true, "cloud.aws-delete": true,
		"selfprotect.guard-files": false, "selfdisable.hooks": false, "canary.read": false, "failclosed.parse": false,
		"zaslon.unknown-tool": false, "engine.internal": false, "policy.project": false, "": false, "nodot": false,
	} {
		if got := c.Eligible(rule); got != want {
			t.Errorf("Eligible(%q) = %v, want %v", rule, got, want)
		}
	}
}

func TestExpiryBounds(t *testing.T) {
	c := mustConfig(t)
	if d, err := c.ClampExpiry(0); err != nil || d != time.Hour {
		t.Errorf("default = %v, %v", d, err)
	}
	for _, d := range []time.Duration{time.Second, 25 * time.Hour, -time.Hour} {
		if _, err := c.ClampExpiry(d); err == nil {
			t.Errorf("%v accepted", d)
		}
	}
}

func newStore(t *testing.T) (*Store, *memFS) {
	t.Helper()
	m := &memFS{files: map[string][]byte{}}
	return Open(m, "/state/approvals.json", mustConfig(t)), m
}

func request() NewApproval {
	return NewApproval{
		Scope: Scope{Kind: KindRule, Value: "git.force-push"}, Shape: "Bash git push --force origin <arg>",
		Project: Project{Path: "/work/proj"},
	}
}

func TestStoreLifecycle(t *testing.T) {
	s, m := newStore(t)
	a, err := s.Add(request(), t0)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 8 || a.Expires != t0.Add(time.Hour).Format(time.RFC3339) {
		t.Errorf("approval = %+v", a)
	}
	if strings.Contains(string(m.files["/state/approvals.json"]), "force origin main") {
		t.Error("a raw command is in the file")
	}
	ext, err := s.Extend(a.ID, 2*time.Hour, t0.Add(30*time.Minute))
	if err != nil || ext.Expires != t0.Add(150*time.Minute).Format(time.RFC3339) {
		t.Errorf("extend = %+v, %v", ext, err)
	}
	if n, _ := s.Prune(t0); n != 0 {
		t.Errorf("pruned %d active approvals", n)
	}
	if n, _ := s.Prune(t0.Add(48 * time.Hour)); n != 1 {
		t.Errorf("pruned %d, want 1", n)
	}
	b, _ := s.Add(request(), t0)
	if err := s.Revoke(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second revoke = %v", err)
	}
}

func TestStoreRefusesWhatTheEngineWouldIgnore(t *testing.T) {
	s, _ := newStore(t)
	for name, mod := range map[string]func(*NewApproval){
		"guard rule":   func(n *NewApproval) { n.Scope.Value = "selfprotect.guard-files" },
		"guard pack":   func(n *NewApproval) { n.Scope = Scope{Kind: KindPack, Value: "selfprotect"} },
		"no shape":     func(n *NewApproval) { n.Shape = "" },
		"no project":   func(n *NewApproval) { n.Project = Project{} },
		"bad kind":     func(n *NewApproval) { n.Scope.Kind = "all" },
		"too long":     func(n *NewApproval) { n.TTL = 48 * time.Hour },
		"empty scope":  func(n *NewApproval) { n.Scope.Value = "" },
		"unknown deny": func(n *NewApproval) { n.Scope.Value = "failclosed.x" },
	} {
		n := request()
		mod(&n)
		if _, err := s.Add(n, t0); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestStoreCorruptAndNewer(t *testing.T) {
	s, m := newStore(t)
	for _, doc := range []string{"{not json", `{"v":99,"approvals":[]}`, `{"v":0,"approvals":[]}`} {
		m.files["/state/approvals.json"] = []byte(doc)
		if _, err := s.List(); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%q: err = %v", doc, err)
		}
		if _, err := s.Add(request(), t0); err == nil {
			t.Errorf("%q: a corrupt file was overwritten", doc)
		}
	}
}

func TestMatch(t *testing.T) {
	c := mustConfig(t)
	rule := Approval{ID: "r", Scope: Scope{KindRule, "git.force-push"}, Shape: "S", Project: Project{Path: "/p"}, Expires: t0.Add(time.Hour).Format(time.RFC3339)}
	pack := Approval{ID: "k", Scope: Scope{KindPack, "git"}, Shape: "S", Project: Project{Path: "/p"}, Expires: t0.Add(time.Hour).Format(time.RFC3339)}
	remote := Approval{ID: "m", Scope: Scope{KindRule, "git.force-push"}, Shape: "S", Project: Project{Remote: "github.com/o/r"}, Expires: t0.Add(time.Hour).Format(time.RFC3339)}
	q := Query{Rule: "git.force-push", Shape: "S", Project: "/p", Now: t0}
	tests := []struct {
		name string
		list []Approval
		mod  func(*Query)
		want string
	}{
		{"rule", []Approval{rule}, nil, "r"},
		{"pack covers a rule of the pack", []Approval{pack}, nil, "k"},
		{"pack does not cover another pack", []Approval{pack}, func(q *Query) { q.Rule = "cloud.delete" }, ""},
		{"other rule", []Approval{rule}, func(q *Query) { q.Rule = "git.reset" }, ""},
		{"other shape", []Approval{rule}, func(q *Query) { q.Shape = "T" }, ""},
		{"empty shape", []Approval{rule}, func(q *Query) { q.Shape = "" }, ""},
		{"other project", []Approval{rule}, func(q *Query) { q.Project = "/q" }, ""},
		{"expired", []Approval{rule}, func(q *Query) { q.Now = t0.Add(2 * time.Hour) }, ""},
		{"exactly at expiry", []Approval{rule}, func(q *Query) { q.Now = t0.Add(time.Hour) }, ""},
		{"no clock", []Approval{rule}, func(q *Query) { q.Now = time.Time{} }, ""},
		{"remote", []Approval{remote}, func(q *Query) { q.Remote = func() string { return "github.com/o/r" } }, "m"},
		{"remote of another clone", []Approval{remote}, func(q *Query) { q.Remote = func() string { return "github.com/o/other" } }, ""},
		{"remote unknown", []Approval{remote}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			qq := q
			if tt.mod != nil {
				tt.mod(&qq)
			}
			got, ok := c.Match(tt.list, qq)
			if ok != (tt.want != "") || got.ID != tt.want {
				t.Errorf("Match = %q, %v; want %q", got.ID, ok, tt.want)
			}
		})
	}
	bad := rule
	bad.Expires = "garbage"
	if _, ok := c.Match([]Approval{bad}, q); ok {
		t.Error("an unreadable expiry counts as active")
	}
}

func TestRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:Org/Repo.git":              "github.com/org/repo",
		"https://user:tok@github.com/Org/Repo.git": "github.com/org/repo",
		"ssh://git@github.com:22/org/repo":         "github.com:22/org/repo",
		"https://github.com/org/repo/":             "github.com/org/repo",
	} {
		if got := NormaliseRemote(in); got != want {
			t.Errorf("NormaliseRemote(%q) = %q, want %q", in, got, want)
		}
	}
	m := &memFS{files: map[string][]byte{filepath.Join("/p", ".git", "config"): []byte("[core]\n\turl = nope\n[remote \"origin\"]\n\turl = git@github.com:o/r.git\n[remote \"up\"]\n\turl = x\n")}}
	if got := RemoteOf(m, "/p"); got != "github.com/o/r" {
		t.Errorf("RemoteOf = %q", got)
	}
	if got := RemoteOf(m, "/none"); got != "" {
		t.Errorf("RemoteOf of a non-repository = %q", got)
	}
}
