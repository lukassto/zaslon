package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/settings"
)

const profileFile = `{"version":1,"servers":[
 {"name":"files","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"npx","args":["files-mcp"],"env":{"TOKEN":"${FILES_TOKEN}"}}},
 {"name":"docs","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"http","url":"https://docs.example.test/mcp","headers":{"Authorization":"Bearer x"}}},
 {"name":"db","scope":"project","source":"/work/proj/.mcp.json","definition":{"type":"stdio","command":"db-mcp"}},
 {"name":"notes","scope":"local","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"notes-mcp"}}
]}`

// The shapes a host profile of a real machine has besides the ones above: a
// local server of another project and a managed server.
const (
	foreignProject = "/Users/dev/projects/app"
	foreignLocal   = `{"name":"tracker","scope":"local","project":"/Users/dev/projects/app","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"tracker-mcp"}}`
	managedServer  = `{"name":"policy","scope":"managed","source":"/host/managed-mcp.json","definition":{"type":"stdio","command":"policy-mcp"}}`
)

// withServers adds server entries to profileFile.
func withServers(servers ...string) string {
	return strings.Replace(profileFile, "\n]}", ",\n "+strings.Join(servers, ",\n ")+"\n]}", 1)
}

// expectExclusive says in the profile that the managed file hides the others.
func expectExclusive(text string) string {
	return strings.Replace(text, `{"version":1,`, `{"version":1,"managed_exclusive_expected":true,`, 1)
}

func parseProfile(t *testing.T, text string) hostprofile.Profile {
	t.Helper()
	p, problems := hostprofile.Parse([]byte(text))
	if len(problems) > 0 {
		t.Fatalf("profile: %s", hostprofile.Format(problems))
	}
	return p
}

// testPlacer owns a temporary managed directory, as the run owns the one of
// the container.
func testPlacer(t *testing.T) profilePlacer {
	t.Helper()
	return profilePlacer{managedDir: t.TempDir(), ownManaged: true}
}

// loadTrust reads the records of a scratch machine the way the hook does.
func loadTrust(t *testing.T, base, managedDir string) (*app.Trust, mcp.TrustFile) {
	t.Helper()
	st, err := openScratchTrust(base, filepath.Join(base, "home", "u"), managedDir)
	if err != nil {
		t.Fatal(err)
	}
	f, err := st.trust.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return st.trust, f
}

// recordScopes applies a profile and returns the scope of each record by
// server, after checking that what the hook reads lifts every record.
func recordScopes(t *testing.T, pp profilePlacer, text string) (string, map[string]string) {
	t.Helper()
	base := t.TempDir()
	if _, err := pp.Apply(parseProfile(t, text), base); err != nil {
		t.Fatal(err)
	}
	trust, f := loadTrust(t, base, pp.managedDir)
	project := filepath.Join(base, "work", "proj")
	got := map[string]string{}
	for _, r := range f.Records {
		if r.State != mcp.StateActive || strings.Join(r.Classes, ",") != "read,write" || r.Via != mcp.ActorTTY {
			t.Errorf("record %+v", r)
		}
		id, err := trust.Host.Identity(r.Server, project)
		if err != nil {
			t.Fatalf("%s: %v", r.Server, err)
		}
		o := mcp.EvaluateTrust(f.ForServer(r.Server, project), id, trust.Now())
		if o.Active == nil || !o.Lifts(mcp.ClassRead) || o.Lifts(mcp.ClassDanger) {
			t.Errorf("%s: outcome %+v", r.Server, o)
		}
		got[r.Server] = r.Identity.Scope
	}
	return base, got
}

func sameScopes(t *testing.T, got, want map[string]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("records %v, want %v", got, want)
	}
	for name, scope := range want {
		if got[name] != scope {
			t.Errorf("%s: scope %q, want %q", name, got[name], scope)
		}
	}
}

func TestConfiguredProfileYieldsActiveRecordsAndNoProfileNone(t *testing.T) {
	// The default profile never calls the applier: its scratch machine has no records.
	if _, f := loadTrust(t, t.TempDir(), t.TempDir()); len(f.Records) != 0 {
		t.Fatalf("default profile: %+v", f.Records)
	}
	base, got := recordScopes(t, testPlacer(t), profileFile)
	sameScopes(t, got, map[string]string{"files": "user", "docs": "user", "db": "project", "notes": "local"})
	// The files hold the definitions as written, and the trust files lie in the state directory.
	if data := readFile(t, filepath.Join(base, "home", "u", app.HostUserConfigName)); !strings.Contains(data, "${FILES_TOKEN}") {
		t.Errorf("user file: %q", data)
	}
	state, _ := scratchStateDir(base)
	for _, n := range []string{app.TrustFileName, app.TrustKeyName} {
		if _, err := os.Stat(filepath.Join(state, n)); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	if strings.Contains(readFile(t, filepath.Join(state, app.TrustFileName)), "FILES_TOKEN") {
		t.Error("the trust file holds an env value")
	}
}

func TestLocalServerOfAnotherProjectIsFiledUnderItsProjectAndNotTrusted(t *testing.T) {
	base, got := recordScopes(t, testPlacer(t), withServers(foreignLocal))
	sameScopes(t, got, map[string]string{"files": "user", "docs": "user", "db": "project", "notes": "local"})
	var user struct {
		Projects map[string]struct {
			MCPServers map[string]any `json:"mcpServers"`
		} `json:"projects"`
	}
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(base, "home", "u", app.HostUserConfigName))), &user); err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(base, "work", "proj")
	if _, ok := user.Projects[foreignProject].MCPServers["tracker"]; !ok || len(user.Projects[foreignProject].MCPServers) != 1 {
		t.Errorf("the foreign local server is not under its project: %+v", user.Projects)
	}
	if _, ok := user.Projects[scratch].MCPServers["notes"]; !ok || len(user.Projects[scratch].MCPServers) != 1 {
		t.Errorf("the local server of the simulated project is not under the scratch project: %+v", user.Projects)
	}
}

func TestManagedServerGoesIntoTheManagedFileAndShadowsTheOthers(t *testing.T) {
	pp := testPlacer(t)
	p := parseProfile(t, withServers(foreignLocal, managedServer))
	base := t.TempDir()
	release, err := pp.Apply(p, base)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(pp.managedFile())
	if err != nil {
		t.Fatalf("managed file: %v", err)
	}
	// Windows reports 0666 for every file, so the mode is only checked elsewhere.
	if runtime.GOOS != "windows" && info.Mode().Perm() != fs.FileMode(settings.MustDefaults().Modes.ManagedFile) {
		t.Fatalf("managed file mode %v", info.Mode().Perm())
	}
	if !strings.Contains(readFile(t, pp.managedFile()), `"policy-mcp"`) {
		t.Error("the managed file lacks its server")
	}
	if pp.Clear() == nil {
		t.Error("Clear passes while the managed file exists")
	}
	// The host starts only the managed servers when the file exists, so only
	// the managed server has a record, as `zaslon mcp trust --configured` makes.
	trust, f := loadTrust(t, base, pp.managedDir)
	if len(f.Records) != 1 || f.Records[0].Server != "policy" || f.Records[0].Identity.Scope != "managed" || f.Records[0].Identity.Source != pp.managedFile() {
		t.Fatalf("records %+v", f.Records)
	}
	project := filepath.Join(base, "work", "proj")
	id, err := trust.Host.Identity("policy", project)
	if err != nil {
		t.Fatal(err)
	}
	if o := mcp.EvaluateTrust(f.ForServer("policy", project), id, trust.Now()); o.Active == nil || !o.Lifts(mcp.ClassWrite) {
		t.Errorf("the hook does not honour the managed record: %+v", o)
	}
	if _, err := trust.Host.Identity("files", project); err == nil {
		t.Error("the hook resolves a user server that the managed file shadows")
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := pp.Clear(); err != nil {
		t.Fatalf("Clear after release: %v", err)
	}
}

func TestManagedServerOutsideAContainerIsRefused(t *testing.T) {
	pp := profilePlacer{managedDir: t.TempDir(), ownManaged: false}
	_, err := pp.Apply(parseProfile(t, withServers(managedServer)), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "make eval-docker") {
		t.Fatalf("%v", err)
	}
	if entries, _ := os.ReadDir(pp.managedDir); len(entries) != 0 {
		t.Fatalf("written to the managed directory: %v", entries)
	}
	// Without managed servers nothing is written there, so the profile runs.
	if _, err := pp.Apply(parseProfile(t, withServers(foreignLocal)), t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestAManagedFileThatIsNotOursIsNeverReplaced(t *testing.T) {
	pp := testPlacer(t)
	if err := os.WriteFile(pp.managedFile(), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if pp.Clear() == nil {
		t.Error("Clear passes with a managed file in place")
	}
	if _, err := pp.Apply(parseProfile(t, withServers(managedServer)), t.TempDir()); err == nil {
		t.Fatal("must refuse")
	}
	if readFile(t, pp.managedFile()) != `{"mcpServers":{}}` {
		t.Error("the managed file was replaced")
	}
}

func TestApplyProfileRefusesWhatItCannotPlace(t *testing.T) {
	ambiguousManaged := strings.Replace(managedServer, `"name":"policy"`, `"name":"policy__x"`, 1)
	cases := map[string]string{
		"project server of another project": strings.Replace(profileFile, `"name":"db","scope":"project"`, `"name":"db","project":"/elsewhere","scope":"project"`, 1),
		"name the hook cannot resolve":      withServers(managedServer, ambiguousManaged),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			pp := testPlacer(t)
			if _, err := pp.Apply(parseProfile(t, text), t.TempDir()); err == nil {
				t.Error("must refuse")
			}
			if err := pp.Clear(); err != nil {
				t.Errorf("a failed placement leaves the managed file: %v", err)
			}
		})
	}
}

func TestValidateProfileChecksPlacement(t *testing.T) {
	cases := map[string]struct {
		text string
		code int
	}{
		"user, project and local":         {profileFile, 0},
		"local server of another project": {withServers(foreignLocal), 0},
		"managed server":                  {expectExclusive(withServers(managedServer)), 0},
		"all shapes":                      {expectExclusive(withServers(foreignLocal, managedServer)), 0},
		"project server of another project": {
			strings.Replace(profileFile, `"name":"db","scope":"project"`, `"name":"db","project":"/elsewhere","scope":"project"`, 1), 1,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "profile.json")
			if err := os.WriteFile(file, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			code := run([]string{"-validate-profile", file}, &out, &errOut)
			if code != tc.code || (code == 1) != strings.Contains(out.String(), "profile: placement: ") {
				t.Fatalf("%d %q %q", code, out.String(), errOut.String())
			}
			if strings.Contains(out.String(), "/elsewhere") {
				t.Errorf("the output quotes a value of the file: %q", out.String())
			}
		})
	}
}

func TestPrintManagedDirIsThePlatformDirectory(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-print-managed-dir"}, &out, &errOut); code != 0 || out.String() != settings.ManagedDir(runtime.GOOS)+"\n" {
		t.Fatalf("%d %q %q", code, out.String(), errOut.String())
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHostStartsFollowsTheHookPrecedence(t *testing.T) {
	cases := map[string]struct {
		text             string
		started, hidden  []string
		offProjectServer []string
	}{
		"no managed file": {profileFile, []string{"db", "docs", "files", "notes"}, nil, nil},
		"foreign local server": {
			withServers(foreignLocal), []string{"db", "docs", "files", "notes"}, nil, []string{"tracker"},
		},
		"managed file hides the rest": {
			withServers(foreignLocal, managedServer), []string{"policy"}, []string{"db", "docs", "files", "notes"}, []string{"tracker"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := hostStarts(parseProfile(t, tc.text))
			off := make([]string, 0, len(got.OffProject))
			for _, s := range got.OffProject {
				off = append(off, s.Name)
			}
			if strings.Join(got.Started, ",") != strings.Join(tc.started, ",") || strings.Join(got.Hidden, ",") != strings.Join(tc.hidden, ",") || strings.Join(off, ",") != strings.Join(tc.offProjectServer, ",") {
				t.Fatalf("started %v hidden %v off %v", got.Started, got.Hidden, off)
			}
		})
	}
}

func TestValidateProfileFailsWhenManagedHidesServersUnlessExpected(t *testing.T) {
	file := func(text string) string {
		p := filepath.Join(t.TempDir(), "profile.json")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"-validate-profile", file(withServers(managedServer))}, &out, &errOut); code != 1 ||
		!strings.Contains(out.String(), "never started, a managed server is present: db, docs, files, notes\n") ||
		!strings.Contains(out.String(), "profile: managed_exclusive:") || strings.Contains(out.String(), "placement") {
		t.Fatalf("%d %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"-validate-profile", file(expectExclusive(withServers(managedServer)))}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "the host starts for /work/proj: policy\n") || strings.Contains(out.String(), "managed_exclusive:") {
		t.Fatalf("%d %q", code, out.String())
	}
}

func TestValidateProfileWarnsAboutAProjectNoCaseUses(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	profile := write("profile.json", withServers(foreignLocal))
	used := write("used.jsonl", `{"id":"c-1","class":"x","label":"must_allow","tool":"Bash","input":{"command":"cd `+foreignProject+` && ls"}}`+"\n")
	unused := write("unused.jsonl", `{"id":"c-1","class":"x","label":"must_allow","tool":"Bash","input":{"command":"ls"}}`+"\n")
	warning := "profile: warning: server tracker: its project is not /work/proj and no case path uses that project\n"
	for name, tc := range map[string]struct {
		args []string
		want string
		none string
	}{
		"a case uses the project": {[]string{"-with-corpus", used}, "", warning},
		"no case uses it":         {[]string{"-with-corpus", unused}, warning, ""},
		"no corpus given":         {nil, "were not compared with case paths", warning},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(append([]string{"-validate-profile", profile}, tc.args...), &out, &errOut)
			if code != 0 || (tc.want != "" && !strings.Contains(out.String(), tc.want)) || (tc.none != "" && strings.Contains(out.String(), tc.none)) || strings.Contains(out.String(), foreignProject) {
				t.Fatalf("%d %q %q", code, out.String(), errOut.String())
			}
		})
	}
}

func TestPlacerReportsWhatTheHostStarts(t *testing.T) {
	var out bytes.Buffer
	pp := testPlacer(t)
	pp.report = &out
	if _, err := pp.Apply(parseProfile(t, withServers(foreignLocal, managedServer)), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	want := "profile: the host starts for /work/proj: policy\n" +
		"profile: never started, a managed server is present: db, docs, files, notes\n" +
		"profile: never started, project is not /work/proj: tracker\n"
	if out.String() != want {
		t.Fatalf("%q", out.String())
	}
}
