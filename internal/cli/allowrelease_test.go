package cli

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
)

var releaseIDRe = regexp.MustCompile(`release (\w{8}) created`)

func releaseHarness(t *testing.T) *harness {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h := newHarness(t)
	h.asking()
	return h
}

func (h *harness) releaseID() string {
	h.t.Helper()
	m := releaseIDRe.FindStringSubmatch(h.out.String())
	if m == nil {
		h.t.Fatalf("no release id in %q", h.out)
	}
	return m[1]
}

func TestAllowReleaseDirectory(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	dir := filepath.Join(h.root, "project", "sub")
	if code := h.run("allow", "--dir", dir, "--for", "2h"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "release to create", "covers:    "+dir, "subagents: no", "expires:   in 2h", "created, expires 2026-12-01T14:00:00Z")
	id := h.releaseID()
	file := string(h.fs.files[h.approvalsFile()])
	h.mustContain("approvals file", file, `"kind": "release"`, `"dir": "`+dir+`"`)
	h.mustNotContain("approvals file", file, `"subagents"`, `"session"`)
	log := readFile(t, h.auditPath())
	h.mustContain("audit", log, `"event":"release_create"`, `"approval":"`+id+`"`, `"reason":"release.dir.cli"`, `"preview":"expires 2026-12-01T14:00:00Z"`, `"project":"`+dir+`"`)

	h.run("allow", "list")
	h.mustContain("list", h.out.String(), id, "release", dir, "main session")
	if code := h.run("allow", "revoke", id); code != ExitOK {
		t.Fatalf("revoke: %d %s", code, h.errb)
	}
	h.run("allow", "list")
	h.mustContain("list", h.out.String(), "no active approvals")
}

func TestAllowReleaseDefaultsAndSubagents(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	if code := h.run("allow", "--dir", ".", "--subagents"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "covers:    "+h.env.Platform.Cwd, "subagents: yes", "expires:   in 1h0m0s", "expires 2026-12-01T13:00:00Z")
	h.mustContain("approvals file", string(h.fs.files[h.approvalsFile()]), `"subagents": true`)
	h.run("allow", "list")
	h.mustContain("list", h.out.String(), "with subagents")
}

func TestAllowReleaseSessionStoresOnlyTheHash(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	if code := h.run("allow", "--session", "sess-plain-id"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	hash := audit.HashSession("sess-plain-id")
	file := string(h.fs.files[h.approvalsFile()])
	h.mustContain("approvals file", file, `"session": "`+hash+`"`)
	h.mustNotContain("approvals file", file, "sess-plain-id")
	log := readFile(t, h.auditPath())
	h.mustContain("audit", log, `"reason":"release.session.cli"`, `"session":"`+hash+`"`)
	h.mustNotContain("audit", log, "sess-plain-id")
	h.mustNotContain("stdout", h.out.String(), "sess-plain-id")
}

func TestAllowReleaseStoresTheResolvedDirectoryToo(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.EvalLinks = func(p string) (string, error) {
		if p == "/ws/link" {
			return "/real/ws", nil
		}
		return p, nil
	}
	if code := h.run("allow", "--dir", "/ws/link/"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	h.mustContain("approvals file", string(h.fs.files[h.approvalsFile()]), `"dir": "/ws/link"`, `"real": "/real/ws"`)
	h.mustContain("stdout", h.out.String(), "/ws/link (links resolved: /real/ws)")
}

func TestAllowReleaseRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		args  []string
		setup func(*harness)
		want  int
		err   string
	}{
		{"agent session", []string{"allow", "--dir", "/ws"}, func(h *harness) { h.vars["CLAUDECODE"] = "1" }, ExitFail, "agent"},
		{"no terminal", []string{"allow", "--dir", "/ws"}, func(h *harness) { h.env.Tty = nil }, ExitFail, "terminal"},
		{"person says no", []string{"allow", "--session", "s"}, func(h *harness) {
			h.env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("n\n")), nil }
		}, ExitFail, "not confirmed"},
		{"over 24 hours", []string{"allow", "--dir", "/ws", "--for", "25h"}, nil, ExitFail, "outside"},
		{"one second", []string{"allow", "--dir", "/ws", "--for", "1s"}, nil, ExitFail, "outside"},
		{"file system root", []string{"allow", "--dir", "/"}, nil, ExitFail, "root"},
		{"directory that does not exist", []string{"allow", "--dir", "/nope"}, func(h *harness) {
			h.env.EvalLinks = func(string) (string, error) { return "", errors.New("no such file") }
		}, ExitFail, "must exist"},
		{"audit off", []string{"allow", "--dir", "/ws"}, func(h *harness) { h.setConfig("audit:\n  enabled: false\n") }, ExitFail, "audit log"},
		{"dir and session", []string{"allow", "--dir", "/ws", "--session", "s"}, nil, ExitUsage, "usage"},
		{"dir with a rule", []string{"allow", "--dir", "/ws", "--rule", testRule}, nil, ExitUsage, "usage"},
		{"dir with a command", []string{"allow", "--dir", "/ws", "--command", "git push --force x"}, nil, ExitUsage, "usage"},
		{"dir with expires", []string{"allow", "--dir", "/ws", "--expires", "1h"}, nil, ExitUsage, "usage"},
		{"for alone", []string{"allow", "--for", "1h", "--command", "git push --force x"}, nil, ExitUsage, "usage"},
		{"subagents alone", []string{"allow", "--subagents", "--command", "git push --force x"}, nil, ExitUsage, "usage"},
		{"ui-confirmed without a release", []string{"allow", "--ui-confirmed", "--command", "git push --force x"}, nil, ExitUsage, "usage"},
		{"stray argument", []string{"allow", "--dir", "/ws", "extra"}, nil, ExitUsage, "usage"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := releaseHarness(t)
			if tt.setup != nil {
				tt.setup(h)
			}
			if code := h.run(tt.args...); code != tt.want {
				t.Fatalf("exit %d, want %d: %s %s", code, tt.want, h.out, h.errb)
			}
			h.mustContain("stderr", h.errb.String(), tt.err)
			if _, ok := h.fs.files[h.approvalsFile()]; ok {
				t.Error("a refused release left an approval")
			}
		})
	}
}

func TestAllowReleaseCannotBeExtended(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.run("allow", "--session", "s")
	id := h.releaseID()
	if code := h.run("allow", "extend", id, "--expires", "3h"); code != ExitFail {
		t.Fatalf("extend exit %d: %s", code, h.out)
	}
	h.mustContain("stderr", h.errb.String(), "cannot be extended")
	h.mustContain("approvals file", string(h.fs.files[h.approvalsFile()]), `"expires": "2026-12-01T13:00:00Z"`)
}

func TestAllowReleaseUI(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil // a client has no terminal and asks no question
	if code := h.run("allow", "--dir", "/ws/proj", "--for", "1h", "--subagents", "--ui-confirmed"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	rel, _ := h.doc()["release"].(map[string]any)
	if rel["scope"] != "dir" || rel["subagents"] != true || rel["expires"] != "2026-12-01T13:00:00Z" || len(rel["id"].(string)) != 8 {
		t.Errorf("release = %v", rel)
	}
	log := readFile(t, h.auditPath())
	h.mustContain("audit", log, `"event":"release_create"`, `"reason":"release.dir.ui"`, `"approval":"`+rel["id"].(string)+`"`)
}

func TestAllowReleaseUIRefusals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(*harness)
		want  string
	}{
		{"agent marker", func(h *harness) { h.vars["CLAUDECODE"] = "1" }, learn.CodeRefusedAgent},
		{"pipe on stdin", func(h *harness) { h.env.Platform.StdinKind = "pipe" }, learn.CodeRefusedStdin},
		{"file on stdin", func(h *harness) { h.env.Platform.StdinKind = "file" }, learn.CodeRefusedStdin},
		{"hook as parent", func(h *harness) { h.env.ParentCommand = func() string { return "/usr/local/bin/zaslon hook pre" } }, learn.CodeRefusedHook},
		{"audit off", func(h *harness) { h.setConfig("audit:\n  enabled: false\n") }, learn.CodeAuditOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := releaseHarness(t)
			h.env.Platform.StdinKind = "null"
			tt.setup(h)
			if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitFail || h.errorCode() != tt.want {
				t.Fatalf("exit %d: %s", code, h.out)
			}
			if _, ok := h.fs.files[h.approvalsFile()]; ok {
				t.Error("a refused release left an approval")
			}
		})
	}
}

func TestAllowReleaseUIRateLimit(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	for i := range 10 {
		if code := h.run("allow", "--session", "s"+string(rune('a'+i)), "--ui-confirmed"); code != ExitOK {
			t.Fatalf("release %d: %d %s", i, code, h.out)
		}
	}
	if code := h.run("allow", "--session", "sz", "--ui-confirmed"); code != ExitFail || h.errorCode() != learn.CodeRateLimited {
		t.Fatalf("eleventh release: %d %s", code, h.out)
	}
	// The terminal path has no such limit: a person is there.
	if code := h.run("allow", "--session", "sz"); code != ExitOK {
		t.Fatalf("terminal release: %d %s", code, h.errb)
	}
	// The log stamps its entries with the real clock, so the test moves past it.
	h.env.Now = func() time.Time { return time.Now().UTC().Add(25 * time.Hour) }
	if code := h.run("allow", "--session", "sy", "--ui-confirmed"); code != ExitOK {
		t.Fatalf("after a day: %d %s", code, h.out)
	}
}

// footJudge is the fake engine of the harness with a footprint, like the real one.
type footJudge struct {
	*fakeJudge
	fp policy.Footprint
}

func (j footJudge) Footprint(policy.Call) policy.Footprint { return j.fp }

func TestExplainShowsTheRelease(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	cwd := h.env.Platform.Cwd
	h.env.Engine = func(EngineInput) (app.Judge, error) {
		return footJudge{h.judge, policy.Footprint{Known: true, Places: [][]string{{cwd}, {cwd + "/a"}}}}, nil
	}
	h.run("allow", "--dir", cwd)
	id := h.releaseID()
	h.run("allow", "--session", "mine")
	sessID := h.releaseID()

	h.run("explain", "git push --force origin main")
	h.mustContain("explain", h.out.String(), "verdict: ask", "released: the scoped release "+id+" (dir: "+cwd+",", "from "+testRule+" to allow")
	h.mustNotContain("explain", h.out.String(), sessID)

	h.run("explain", "--session", "mine", "git push --force origin main")
	h.mustContain("explain", h.out.String(), "released:")

	h.run("explain", "--taint", "untrusted", "git push --force origin main")
	h.mustNotContain("explain", h.out.String(), "released:")
	h.run("explain", "ls")
	h.mustNotContain("explain", h.out.String(), "released:")

	h.env.Engine = func(EngineInput) (app.Judge, error) {
		return footJudge{h.judge, policy.Footprint{Known: true, Places: [][]string{{"/etc/hosts"}}}}, nil
	}
	h.run("explain", "git push --force origin main")
	h.mustNotContain("explain, path outside", h.out.String(), "scoped release "+id)
}

func TestReleaseLowersAnAskInTheHook(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.judge.decide = func(policy.Call, taint.State) policy.Decision {
		return policy.Decision{Verdict: policy.Ask, RuleID: testRule, Reason: "force push"}
	}
	// The hook lowers nothing for a judge that cannot report a footprint, so the
	// fake engine reports a plain one, like the real engine does for this call.
	h.env.Engine = func(EngineInput) (app.Judge, error) {
		return footJudge{h.judge, policy.Footprint{Known: true, Places: [][]string{{h.env.Platform.Cwd}}, Commands: []string{"git"}}}, nil
	}
	h.run("allow", "--session", "sess1")
	hookDoc := `{"hook_event_name":"PreToolUse","session_id":"sess1","cwd":"` + h.env.Platform.Cwd + `","tool_name":"Bash","tool_input":{"command":"git push --force origin main"}}`
	h.stdin(hookDoc)
	h.run("hook", "pre")
	if h.out.Len() != 0 {
		t.Errorf("a released call is not silent: %s", h.out)
	}
	h.stdin(strings.Replace(hookDoc, "sess1", "sess2", 1))
	h.run("hook", "pre")
	if dec, _ := permission(t, h.out.String()); dec != "ask" {
		t.Errorf("another session: %q", h.out)
	}
}

// TestReleaseAuditLinesVerifyWithTheOldReader pins that no line a release
// writes has a field the 0.1.x entry layout lacks: 0.1.x verifies a line by
// decoding it into its own Entry and encoding it again, so a field it does not
// know would make `audit verify` of that binary call the log broken.
func TestReleaseAuditLinesVerifyWithTheOldReader(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.run("allow", "--dir", "/ws/p")
	h.run("allow", "--session", "s1")
	h.env.Platform.StdinKind = "null"
	h.run("allow", "--session", "s2", "--ui-confirmed")
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(readFile(t, h.auditPath())), "\n") {
		// Each release also writes a presence entry, which the 0.1.x layout
		// reproduces as well and is checked below with the others.
		if strings.Contains(l, `"event":"release_create"`) {
			lines = append(lines, l)
		}
	}
	if len(lines) != 3 {
		t.Fatalf("log = %v", lines)
	}
	for _, l := range strings.Split(strings.TrimSpace(readFile(t, h.auditPath())), "\n") {
		var old oldEntry
		if err := json.Unmarshal([]byte(l), &old); err != nil {
			t.Fatal(err)
		}
		again, err := json.Marshal(old)
		if err != nil || string(again) != l {
			t.Errorf("the 0.1.x layout does not reproduce the line:\n%s\n%s", l, again)
		}
	}
}

// oldEntry is the audit entry of 0.1.1, field for field and in its order.
type oldEntry struct {
	Version       int    `json:"v"`
	Time          string `json:"time"`
	Session       string `json:"session,omitempty"`
	Event         string `json:"event"`
	Tool          string `json:"tool,omitempty"`
	Verdict       string `json:"verdict,omitempty"`
	Rule          string `json:"rule,omitempty"`
	Monitored     bool   `json:"monitored,omitempty"`
	Reason        string `json:"reason,omitempty"`
	InputSHA256   string `json:"input_sha256,omitempty"`
	Preview       string `json:"preview,omitempty"`
	Host          string `json:"host,omitempty"`
	ToolUse       string `json:"tool_use,omitempty"`
	Project       string `json:"project,omitempty"`
	Shape         string `json:"shape,omitempty"`
	Rewrite       string `json:"rewrite,omitempty"`
	Tainted       bool   `json:"tainted,omitempty"`
	Approval      string `json:"approval,omitempty"`
	ZaslonVersion string `json:"zaslon_version,omitempty"`
	Prev          string `json:"prev"`
	Hash          string `json:"hash,omitempty"`
}

// TestAllowWithoutReleaseFlagsIsUnchanged pins the typed form: its output, its
// file and its usage errors stay the ones 0.1.x had.
func TestAllowWithoutReleaseFlagsIsUnchanged(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	if code := h.run("allow", "--command", "git push --force origin main", "--expires", "30m"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h.errb)
	}
	want := "approval to create:\n  scope:   rule git.force-push\n  shape:   Bash git push --force origin <arg>\n  project: " + h.env.Platform.Cwd + "\n  expires: in 30m0s\n"
	if !strings.HasPrefix(h.out.String(), want) || !strings.Contains(h.out.String(), "approval ") {
		t.Errorf("output = %q", h.out)
	}
	file := string(h.fs.files[h.approvalsFile()])
	h.mustContain("file", file, `"v": 1`)
	h.mustNotContain("file", file, `"release"`, `"v": 2`)
	for _, args := range [][]string{{"allow"}, {"allow", "--command", "x", "--shape", "y"}, {"allow", "--bogus"}} {
		if code := h.run(args...); code != ExitUsage {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}

func TestExpandHome(t *testing.T) {
	t.Parallel()
	sep := string(filepath.Separator)
	const home = "HOME"
	for _, tc := range []struct{ name, in, want string }{
		{"bare tilde", "~", home},
		{"tilde and subdirectory", "~/sub", home + "/sub"},
		{"tilde and native separator", "~" + sep + "sub", home + sep + "sub"},
		{"8.3 short path", `C:\Users\JOHNDO~1\proj`, `C:\Users\JOHNDO~1\proj`},
		{"tilde inside a name", "/tmp/a~b", "/tmp/a~b"},
		{"tilde starting a name", "~user/x", "~user/x"},
		{"no tilde", "/tmp/proj", "/tmp/proj"},
	} {
		if got := expandHome(tc.in, home); got != tc.want {
			t.Errorf("%s: expandHome(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}
