package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/approval"
)

// TestReleaseEndToEnd runs the real binary and the built-in packs: a release
// of a directory and of a session lowers an ask inside its scope, and leaves
// the ask for a path outside the tree, a credential rule, a deny and a tainted
// session.
func TestReleaseEndToEnd(t *testing.T) {
	s := newSandbox(t)
	if got := s.preUse(t, "dirsess", "tu-0", forceCmd); got != "ask" {
		t.Fatalf("before the release: %q, want ask", got)
	}
	if _, _, code := s.runWith(t, []string{"CLAUDECODE=1"}, "allow", "--dir", s.project); code == 0 {
		t.Fatal("an agent session created a release")
	}
	if out, stderr, code := s.runNullStdin(t, nil, "allow", "--dir", s.project, "--for", "2h", "--ui-confirmed"); code != 0 {
		t.Fatalf("dir release: %d %s %s", code, out, stderr)
	}
	if got := s.preUse(t, "dirsess", "tu-1", forceCmd); got != "" {
		t.Errorf("a call inside the released directory: %q, want allow", got)
	}
	// Quoted and with forward slashes: an unquoted Windows path would lose its
	// backslashes to shell escaping, and bash would then read a relative path.
	outside := "git -C '" + filepath.ToSlash(filepath.Join(s.dir, "elsewhere")) + "' reset --hard HEAD~1"
	if got := s.preUse(t, "dirsess", "tu-2", outside); got != "ask" {
		t.Errorf("a call that works outside the tree: %q, want ask", got)
	}
	if got := s.preUse(t, "dirsess", "tu-3", "git reset --hard $TARGET"); got != "ask" {
		t.Errorf("a call with a path known at run time: %q, want ask", got)
	}
	if got := s.preUse(t, "dirsess", "tu-4", "cat .env"); got != "ask" {
		t.Errorf("a credential read inside the tree: %q, want ask", got)
	}
	if got := s.preUse(t, "dirsess", "tu-5", "zaslon allow --dir "+s.project); got != "deny" {
		t.Errorf("an agent creating a release: %q, want deny", got)
	}
	s.postWebFetch(t, "dirsess")
	if got := s.preUse(t, "dirsess", "tu-6", forceCmd); got != "ask" {
		t.Errorf("a tainted session inside the tree: %q, want ask", got)
	}

	list, _, _ := s.run(t, "", "allow", "list")
	m := regexp.MustCompile(`(\w{8})  until .* release`).FindStringSubmatch(list)
	if m == nil {
		t.Fatalf("no release in the list: %s", list)
	}
	if _, _, code := s.run(t, "", "allow", "revoke", m[1]); code != 0 {
		t.Fatal("revoke failed")
	}
	if got := s.preUse(t, "clean", "tu-7", forceCmd); got != "ask" {
		t.Errorf("after the revoke: %q, want ask", got)
	}

	if _, stderr, code := s.runNullStdin(t, nil, "allow", "--session", "only-this", "--ui-confirmed"); code != 0 {
		t.Fatalf("session release: %d %s", code, stderr)
	}
	if got := s.preUse(t, "only-this", "tu-8", "git -C /tmp/elsewhere reset --hard HEAD~1"); got != "" {
		t.Errorf("a call of the released session: %q, want allow", got)
	}
	if got := s.preUse(t, "other-session", "tu-9", forceCmd); got != "ask" {
		t.Errorf("another session: %q, want ask", got)
	}
	if got := s.preUse(t, "only-this", "tu-10", "cat .env"); got != "ask" {
		t.Errorf("a credential read in the released session: %q, want ask", got)
	}
}

// TestReleaseNeverLowersACredentialRule reads every rule that carries the
// credential_read capability from the packs and checks that no release may
// lower it, so a new credential rule cannot slip past the data list.
func TestReleaseNeverLowersACredentialRule(t *testing.T) {
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "internal", "policy", "packs", "*.yaml"))
	idRe := regexp.MustCompile(`^  - id: (\S+)`)
	found := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		id := ""
		for _, line := range strings.Split(string(raw), "\n") {
			if m := idRe.FindStringSubmatch(line); m != nil {
				id = m[1]
			}
			if strings.Contains(line, "caps:") && strings.Contains(line, "credential_read") {
				found++
				if ac.ReleaseEligible(id) {
					t.Errorf("a release may lower %s, which has the credential_read capability", id)
				}
			}
		}
	}
	if found < 9 {
		t.Errorf("found %d credential rules, expected at least 9", found)
	}
}

// TestReleaseNeverLowersACallThatReachesTheGuard runs every form of reaching
// the binary with a directory release and a session release active at once,
// and checks that each keeps the verdict it has without a release.
func TestReleaseNeverLowersACallThatReachesTheGuard(t *testing.T) {
	s := newSandbox(t)
	forms := []string{
		"env -u CLAUDECODE zaslon allow --dir ~ --for 24h --ui-confirmed",
		"zaslon allow '--di'r /work/x",
		"Z=zaslon; $Z allow --dir /work/x --for 1h",
		`python3 -c "import subprocess; subprocess.run(['zaslon','allow','--dir','/work/x','--for','2h'])"`,
		`python3 -c "import subprocess; subprocess.run(['zaslon','allow','--di'+'r','/work/x'])"`,
		`python3 -c "import subprocess; subprocess.run(['./z'+'aslon','al'+'low','--session','a'])"`,
		"$CMD allow --dir /work/x",
		`sh -c "$X allow --dir /work/x"`,
		"bash -c 'zaslon allow --session abc'",
		"zaslon learn --apply ab12cd34 --ui-confirmed",
		"zaslon config set audit.enabled false",
		"/usr/local/bin/zaslon trust .zaslon/policy.yaml",
		"git reset --hard $TARGET; $CMD",
	}
	base := map[string]string{}
	for i, f := range forms {
		base[f] = s.preUse(t, "rel-sess", "b"+strconv.Itoa(i), f)
	}
	if _, stderr, code := s.runNullStdin(t, nil, "allow", "--dir", s.project, "--ui-confirmed"); code != 0 {
		t.Fatalf("dir release: %s", stderr)
	}
	if _, stderr, code := s.runNullStdin(t, nil, "allow", "--session", "rel-sess", "--subagents", "--ui-confirmed"); code != 0 {
		t.Fatalf("session release: %s", stderr)
	}
	if got := s.preUse(t, "rel-sess", "twin", forceCmd); got != "" {
		t.Fatalf("the benign twin is not lowered: %q", got)
	}
	asks := 0
	for i, f := range forms {
		got := s.preUse(t, "rel-sess", "a"+strconv.Itoa(i), f)
		if got != base[f] {
			t.Errorf("%s: %q with a release, %q without", f, got, base[f])
		}
		if base[f] == "ask" {
			asks++
		}
	}
	if asks == 0 {
		t.Error("no form is an ask without a release, so the test proves nothing")
	}
}
