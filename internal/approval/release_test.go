package approval

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/migrate"
)

const relPath = "/state/approvals.json"

func relStore(t *testing.T) (*Store, *memFS) {
	t.Helper()
	m := &memFS{files: map[string][]byte{}}
	return Open(m, relPath, mustConfig(t)), m
}

func foot(known bool, places ...[]string) Footprint { return Footprint{Known: known, Places: places} }

func TestAddReleaseBounds(t *testing.T) {
	tests := []struct {
		name string
		n    NewRelease
		err  string
	}{
		{"directory, default lifetime", NewRelease{Release: Release{Dir: "/work/x"}}, ""},
		{"session, default lifetime", NewRelease{Release: Release{Session: "abcd"}}, ""},
		{"exactly the maximum", NewRelease{Release: Release{Dir: "/work/x"}, TTL: 24 * time.Hour}, ""},
		{"over the maximum", NewRelease{Release: Release{Dir: "/work/x"}, TTL: 24*time.Hour + time.Second}, "outside"},
		{"under the minimum", NewRelease{Release: Release{Dir: "/work/x"}, TTL: time.Second}, "outside"},
		{"neither scope", NewRelease{}, "one directory or one session"},
		{"both scopes", NewRelease{Release: Release{Dir: "/work/x", Session: "abcd"}}, "one directory or one session"},
		{"relative directory", NewRelease{Release: Release{Dir: "work/x"}}, "absolute"},
		{"file system root", NewRelease{Release: Release{Dir: "/"}}, "root"},
		{"drive root", NewRelease{Release: Release{Dir: "C:/"}}, "root"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := relStore(t)
			a, err := s.AddRelease(tt.n, t0)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.Kind != KindRelease || a.Release == nil || len(a.ID) != 8 {
				t.Errorf("approval = %+v", a)
			}
		})
	}
}

func TestReleaseDefaultsAndRevoke(t *testing.T) {
	s, _ := relStore(t)
	a, err := s.AddRelease(NewRelease{Release: Release{Dir: "/work/x"}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if want := t0.Add(time.Hour).Format(time.RFC3339); a.Expires != want {
		t.Errorf("expires = %s, want the one hour default %s", a.Expires, want)
	}
	if _, err := s.Extend(a.ID, 2*time.Hour, t0); !errors.Is(err, ErrReleaseExtend) {
		t.Errorf("extend err = %v", err)
	}
	if err := s.Revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Errorf("list after revoke = %v", list)
	}
	if err := s.Revoke(a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second revoke err = %v", err)
	}
}

func TestReleaseSurvivesTheFile(t *testing.T) {
	s, m := relStore(t)
	if _, err := s.AddRelease(NewRelease{Release: Release{Dir: "/work/x", Real: "/real/x", Subagents: true}}, t0); err != nil {
		t.Fatal(err)
	}
	list, err := Open(m, relPath, mustConfig(t)).List()
	if err != nil || len(list) != 1 || list[0].Release == nil || list[0].Release.Real != "/real/x" || !list[0].Release.Subagents {
		t.Fatalf("list = %+v, err %v", list, err)
	}
}

func TestMatchReleaseDirectory(t *testing.T) {
	c := mustConfig(t)
	rel := func(r Release) []Approval {
		return []Approval{{ID: "r1", Kind: KindRelease, Release: &r, Expires: t0.Add(time.Hour).Format(time.RFC3339)}}
	}
	tree := Release{Dir: "/work/x"}
	linked := Release{Dir: "/work/link", Real: "/real/x"}
	tests := []struct {
		name string
		rel  []Approval
		rule string
		foot Footprint
		want bool
	}{
		{"cwd and file inside", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/x/a/b.txt"}), true},
		{"the tree itself", rel(tree), "git.force-push", foot(true, []string{"/work/x"}), true},
		{"sibling with the same prefix", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/xy/a"}), false},
		{"one path of several outside", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/x/a"}, []string{"/etc/hosts"}), false},
		{"cwd outside", rel(tree), "git.force-push", foot(true, []string{"/work/y"}, []string{"/work/x/a"}), false},
		{"parent directory", rel(tree), "git.force-push", foot(true, []string{"/work"}), false},
		{"path with dot dot escaping", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/x/../y/a"}), false},
		{"unknown cwd", rel(tree), "git.force-push", foot(false, []string{"/work/x"}), false},
		{"no place at all", rel(tree), "git.force-push", foot(true), false},
		{"an empty place", rel(tree), "git.force-push", foot(true, []string{}), false},
		{"relative form", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"a/b"}), false},
		{"link inside leads out", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/x/out", "/etc"}), false},
		{"outside name leads in", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/tmp/ln", "/work/x/a"}), false},
		{"link inside leads in", rel(tree), "git.force-push", foot(true, []string{"/work/x"}, []string{"/work/x/ln", "/work/x/deep/a"}), true},
		{"tree reached by its link", rel(linked), "git.force-push", foot(true, []string{"/work/link/a", "/real/x/a"}), true},
		{"tree reached by its real name", rel(linked), "git.force-push", foot(true, []string{"/real/x/a"}), true},
		{"linked tree, one form outside", rel(linked), "git.force-push", foot(true, []string{"/work/link/a", "/elsewhere/a"}), false},
		{"expired at the end", []Approval{{ID: "r1", Kind: KindRelease, Release: &tree, Expires: t0.Format(time.RFC3339)}}, "git.force-push", foot(true, []string{"/work/x"}), false},
		{"no expiry date", []Approval{{ID: "r1", Kind: KindRelease, Release: &tree, Expires: "x"}}, "git.force-push", foot(true, []string{"/work/x"}), false},
		{"guard rule", rel(tree), "selfprotect.guard-file-write", foot(true, []string{"/work/x"}), false},
		{"canary rule", rel(tree), "canary.decoy-read", foot(true, []string{"/work/x"}), false},
		{"credential pack", rel(tree), "secrets.credential-read", foot(true, []string{"/work/x"}), false},
		{"cloud credential rule", rel(tree), "cloud.kubectl-delete-secret", foot(true, []string{"/work/x"}), false},
		{"rule without a pack", rel(tree), "nopack", foot(true, []string{"/work/x"}), false},
		{"other cloud rule", rel(tree), "cloud.kubectl-delete-prod", foot(true, []string{"/work/x"}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got := c.MatchRelease(tt.rel, ReleaseQuery{Rule: tt.rule, Session: "s", Foot: tt.foot, Now: t0})
			if got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchReleaseExpiryAtBothEnds(t *testing.T) {
	c := mustConfig(t)
	s, _ := relStore(t)
	a, err := s.AddRelease(NewRelease{Release: Release{Dir: "/work/x"}, TTL: time.Hour}, t0)
	if err != nil {
		t.Fatal(err)
	}
	f := foot(true, []string{"/work/x/a"})
	for _, tt := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before creation counts as active", t0.Add(-time.Second), true},
		{"at creation", t0, true},
		{"one second before expiry", t0.Add(time.Hour - time.Second), true},
		{"at expiry", t0.Add(time.Hour), false},
		{"after expiry", t0.Add(time.Hour + time.Second), false},
		{"zero clock", time.Time{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, got := c.MatchRelease([]Approval{a}, ReleaseQuery{Rule: "git.force-push", Foot: f, Now: tt.now})
			if got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchReleaseSessionAndSubagents(t *testing.T) {
	c := mustConfig(t)
	exp := t0.Add(time.Hour).Format(time.RFC3339)
	main := []Approval{{ID: "r1", Kind: KindRelease, Expires: exp, Release: &Release{Session: "aaaa"}}}
	subs := []Approval{{ID: "r2", Kind: KindRelease, Expires: exp, Release: &Release{Session: "aaaa", Subagents: true}}}
	dirSubs := []Approval{{ID: "r3", Kind: KindRelease, Expires: exp, Release: &Release{Dir: "/work/x", Subagents: true}}}
	in := foot(true, []string{"/work/x"})
	tests := []struct {
		name string
		list []Approval
		q    ReleaseQuery
		want bool
	}{
		{"same session", main, ReleaseQuery{Session: "aaaa", Foot: in}, true},
		{"other session", main, ReleaseQuery{Session: "bbbb", Foot: in}, false},
		{"no session", main, ReleaseQuery{Foot: in}, false},
		{"session scope needs no known place", main, ReleaseQuery{Session: "aaaa", Foot: foot(false)}, true},
		{"subagent without the flag", main, ReleaseQuery{Session: "aaaa", Subagent: true, Foot: in}, false},
		{"subagent with the flag", subs, ReleaseQuery{Session: "aaaa", Subagent: true, Foot: in}, true},
		{"main session with the flag set", subs, ReleaseQuery{Session: "aaaa", Foot: in}, true},
		{"directory, subagent with the flag", dirSubs, ReleaseQuery{Subagent: true, Foot: in}, true},
		{"directory, subagent outside", dirSubs, ReleaseQuery{Subagent: true, Foot: foot(true, []string{"/etc"})}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.q.Rule, tt.q.Now = "git.force-push", t0
			if _, got := c.MatchRelease(tt.list, tt.q); got != tt.want {
				t.Errorf("match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTypedMatchIgnoresReleases(t *testing.T) {
	c := mustConfig(t)
	rel := Approval{ID: "r1", Kind: KindRelease, Release: &Release{Dir: "/p"}, Project: Project{Path: "/p"}, Shape: "Bash x", Expires: t0.Add(time.Hour).Format(time.RFC3339), Scope: Scope{Kind: KindRule, Value: "git.force-push"}}
	if _, ok := c.Match([]Approval{rel}, Query{Rule: "git.force-push", Shape: "Bash x", Project: "/p", Now: t0}); ok {
		t.Error("a release matched as a typed approval")
	}
}

func TestReleaseConfigIsValidated(t *testing.T) {
	base := string(configYAML)
	for name, bad := range map[string]string{
		"default over max":  strings.Replace(base, "    default: 1h\n    max: 24h\n  # Releases", "    default: 48h\n    max: 24h\n  # Releases", 1),
		"no ui limit":       strings.Replace(base, "ui_max_per_day: 10", "ui_max_per_day: 0", 1),
		"no never prefixes": strings.Replace(base, "    - secrets.\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if bad == base {
				t.Fatal("the test edit did not change the configuration")
			}
			if _, err := ParseConfig([]byte(bad)); err == nil {
				t.Error("an invalid release configuration was accepted")
			}
		})
	}
}

// A file 0.1.x wrote: a typed approval and a learned one, version 1.
const file01x = `{
  "v": 1,
  "approvals": [
    {"id": "aaaa1111", "scope": {"kind": "rule", "value": "git.force-push"}, "shape": "Bash git push --force origin <arg>", "project": {"path": "/p"}, "created": "2026-12-01T12:00:00Z", "expires": "2026-12-01T13:00:00Z"},
    {"id": "bbbb2222", "scope": {"kind": "pack", "value": "git"}, "shape": "Bash git reset --hard", "project": {"remote": "github.com/x/y"}, "created": "2026-12-01T12:00:00Z", "expires": "2026-12-01T13:00:00Z", "kind": "learned", "basis": "b", "suggestion": "s"}
  ]
}`

func TestVersionOneFileLoadsAndStaysVersionOne(t *testing.T) {
	m := &memFS{files: map[string][]byte{relPath: []byte(file01x)}}
	s := Open(m, relPath, mustConfig(t))
	list, err := s.List()
	if err != nil || len(list) != 2 || list[0].ID != "aaaa1111" || list[1].Kind != KindLearned {
		t.Fatalf("list = %+v, err %v", list, err)
	}
	c := mustConfig(t)
	now := time.Date(2026, 12, 1, 12, 30, 0, 0, time.UTC)
	if a, ok := c.Match(list, Query{Rule: "git.force-push", Shape: "Bash git push --force origin <arg>", Project: "/p", Now: now}); !ok || a.ID != "aaaa1111" {
		t.Errorf("typed approval no longer matches: %+v %v", a, ok)
	}
	// Writing without a release keeps version 1 and drops no field.
	if err := s.Revoke("bbbb2222"); err != nil {
		t.Fatal(err)
	}
	out := string(m.files[relPath])
	if !strings.Contains(out, `"v": 1`) || strings.Contains(out, "release") || !strings.Contains(out, "aaaa1111") {
		t.Errorf("file = %s", out)
	}
}

func TestReleaseMakesTheFileVersionTwoAndRevokeGoesBack(t *testing.T) {
	m := &memFS{files: map[string][]byte{relPath: []byte(file01x)}}
	s := Open(m, relPath, mustConfig(t))
	a, err := s.AddRelease(NewRelease{Release: Release{Session: "abcd"}}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m.files[relPath]), `"v": 2`) {
		t.Fatalf("file = %s", m.files[relPath])
	}
	if err := s.Revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m.files[relPath]), `"v": 1`) {
		t.Errorf("file = %s", m.files[relPath])
	}
}

// oldApproval and oldFile are the 0.1.x reader of the approvals file: an
// unknown field is dropped, a version above 1 is refused.
type oldApproval struct {
	ID    string `json:"id"`
	Scope struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"scope"`
	Shape   string `json:"shape"`
	Project struct {
		Path   string `json:"path"`
		Remote string `json:"remote"`
	} `json:"project"`
	Expires string `json:"expires"`
}

type oldFile struct {
	Version   int           `json:"v"`
	Approvals []oldApproval `json:"approvals"`
}

// TestOlderBinaryRefusesAFileWithARelease pins what 0.1.x does with a release:
// it refuses the file by its version, and even if it read the entry, the entry
// has no scope, shape or project, so no 0.1.x match can hold for it.
func TestOlderBinaryRefusesAFileWithARelease(t *testing.T) {
	s, m := relStore(t)
	if _, err := s.AddRelease(NewRelease{Release: Release{Dir: "/work/x"}}, t0); err != nil {
		t.Fatal(err)
	}
	var f oldFile
	if err := json.Unmarshal(m.files[relPath], &f); err != nil {
		t.Fatal(err)
	}
	var newer *migrate.NewerError
	if err := migrate.CheckKnown("approvals", relPath, f.Version, 1); !errors.As(err, &newer) {
		t.Fatalf("0.1.x accepts version %d", f.Version)
	}
	a := f.Approvals[0]
	if a.Shape != "" || a.Scope.Value != "" || a.Project.Path != "" || a.Project.Remote != "" {
		t.Errorf("a release reads as a broader approval to 0.1.x: %+v", a)
	}
}

func TestTouchesGuard(t *testing.T) {
	c := mustConfig(t)
	tests := []struct {
		name string
		f    Footprint
		want bool
	}{
		{"nothing", Footprint{Known: true, Commands: []string{"git"}, Texts: []string{"git push"}}, false},
		{"the binary", Footprint{Commands: []string{"zaslon"}}, true},
		{"a guard rule matched", Footprint{GuardRule: true}, true},
		{"computed command word", Footprint{ComputedWord: true}, true},
		{"binary named in text", Footprint{Commands: []string{"sh"}, Texts: []string{"Z=ZASLON; $Z"}}, true},
		{"approval verb in literal text", Footprint{Commands: []string{"git"}, Texts: []string{"git config --list"}}, false},
		{"approval verb with a computed argument", Footprint{Commands: []string{"git"}, Computed: true, Texts: []string{"git config $X"}}, true},
		{"computed argument without a verb", Footprint{Commands: []string{"rm"}, Computed: true, Texts: []string{"rm $X"}}, false},
		{"interpreter code with a verb", Footprint{Commands: []string{"python3"}, Computed: true, InlineCode: true, Texts: []string{"os.system('al'+'low')"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.TouchesGuard(tt.f); got != tt.want {
				t.Errorf("TouchesGuard = %v, want %v", got, tt.want)
			}
		})
	}
	rel := []Approval{{ID: "r", Kind: KindRelease, Release: &Release{Session: "s"}, Expires: t0.Add(time.Hour).Format(time.RFC3339)}}
	if _, ok := c.MatchRelease(rel, ReleaseQuery{Rule: "git.force-push", Session: "s", Foot: Footprint{Commands: []string{"zaslon"}}, Now: t0}); ok {
		t.Error("a session release lowered a call of the binary")
	}
}
