package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/mcp"
)

const profileFile = `{"version":1,"servers":[
 {"name":"files","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"npx","args":["files-mcp"],"env":{"TOKEN":"${FILES_TOKEN}"}}},
 {"name":"docs","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"http","url":"https://docs.example.test/mcp","headers":{"Authorization":"Bearer x"}}},
 {"name":"db","scope":"project","source":"/work/proj/.mcp.json","definition":{"type":"stdio","command":"db-mcp"}},
 {"name":"notes","scope":"local","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"notes-mcp"}}
]}`

func parseProfile(t *testing.T, text string) hostprofile.Profile {
	t.Helper()
	p, problems := hostprofile.Parse([]byte(text))
	if len(problems) > 0 {
		t.Fatalf("profile: %s", hostprofile.Format(problems))
	}
	return p
}

// loadTrust reads the records of a scratch machine the way the hook does.
func loadTrust(t *testing.T, base string) (*app.Trust, mcp.TrustFile) {
	t.Helper()
	st, err := openScratchTrust(base, filepath.Join(base, "home", "u"))
	if err != nil {
		t.Fatal(err)
	}
	trust := st.trust
	f, err := trust.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return trust, f
}

func TestConfiguredProfileYieldsActiveRecordsAndNoProfileNone(t *testing.T) {
	// The default profile never calls the applier: its scratch machine has no records.
	empty := t.TempDir()
	if _, f := loadTrust(t, empty); len(f.Records) != 0 {
		t.Fatalf("default profile: %+v", f.Records)
	}

	base := t.TempDir()
	if err := applyProfile(parseProfile(t, profileFile), base); err != nil {
		t.Fatal(err)
	}
	trust, f := loadTrust(t, base)
	got := map[string]string{}
	for _, r := range f.Records {
		if r.State != mcp.StateActive || strings.Join(r.Classes, ",") != "read,write" || r.Via != mcp.ActorTTY {
			t.Errorf("record %+v", r)
		}
		got[r.Server] = r.Identity.Scope
	}
	want := map[string]string{"files": "user", "docs": "user", "db": "project", "notes": "local"}
	if len(got) != len(want) {
		t.Fatalf("records %v, want %v", got, want)
	}
	for name, scope := range want {
		if got[name] != scope {
			t.Errorf("%s: scope %q, want %q", name, got[name], scope)
		}
	}
	// What the hook reads from the same files matches every record.
	project := filepath.Join(base, "work", "proj")
	for _, r := range f.Records {
		id, err := trust.Host.Identity(r.Server, project)
		if err != nil {
			t.Fatalf("%s: %v", r.Server, err)
		}
		o := mcp.EvaluateTrust(f.ForServer(r.Server, project), id, trust.Now())
		if o.Active == nil || !o.Lifts(mcp.ClassRead) || o.Lifts(mcp.ClassDanger) {
			t.Errorf("%s: outcome %+v", r.Server, o)
		}
	}
	// The files hold the definitions as written, and the trust files lie in the state directory.
	data, err := os.ReadFile(filepath.Join(base, "home", "u", app.HostUserConfigName))
	if err != nil || !strings.Contains(string(data), "${FILES_TOKEN}") {
		t.Errorf("user file: %q %v", data, err)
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

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestApplyProfileRefusesWhatItCannotPlace(t *testing.T) {
	cases := map[string]string{
		"managed scope":   strings.Replace(profileFile, `"name":"files","scope":"user"`, `"name":"files","scope":"managed"`, 1),
		"foreign project": strings.Replace(profileFile, `"name":"db","scope":"project"`, `"name":"db","project":"/elsewhere","scope":"project"`, 1),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if err := applyProfile(parseProfile(t, text), t.TempDir()); err == nil {
				t.Error("must refuse")
			}
		})
	}
}
