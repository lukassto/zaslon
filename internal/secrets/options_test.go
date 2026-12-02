package secrets

import (
	"errors"
	"runtime"
	"strings"
	"testing"
)

func TestLimitsOverrideAndValidate(t *testing.T) {
	r, err := New(Options{Limits: Limits{MaxInput: 100, ChunkSize: 64, ChunkOverlap: 8, MaxMatchesPerRule: 3, SeedWindow: 50, MaxRepeatScan: 10, MaxPathLen: 20, MaxBraceAlternatives: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if r.limits.MaxInput != 100 || r.limits.ChunkSize != 64 || r.limits.Repeat.MaxScan != 10 {
		t.Fatalf("overrides not applied: %+v", r.limits)
	}
	out, f := r.Redact(strings.Repeat("a", 150))
	if len(f) != 1 || f[0].Rule != RuleOversize || f[0].Start != 100 || !strings.HasSuffix(out, "]") {
		t.Fatalf("a smaller MaxInput must cut the scan: %q %v", out, f)
	}
	if m, ok := r.CredentialPath("/"+strings.Repeat("a/", 20), "/home/dev"); !ok || m.Rule != "path-too-long" {
		t.Fatalf("MaxPathLen not applied: %+v %v", m, ok)
	}
	for name, l := range map[string]Limits{
		"negative":        {MaxInput: -1},
		"overlap too big": {ChunkSize: 10, ChunkOverlap: 10},
	} {
		if _, err := New(Options{Limits: l}); err == nil {
			t.Errorf("%s limits were accepted", name)
		}
	}
}

func TestMatchCapRedactsTheRest(t *testing.T) {
	r, err := New(Options{Limits: Limits{MaxMatchesPerRule: 5}})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	var b strings.Builder
	for i := 0; i < 30; i++ {
		k := awsLikeKey(uint64(900 + i))
		keys = append(keys, k)
		b.WriteString(k + " ")
	}
	out, f := r.Redact(b.String())
	for _, k := range keys {
		if strings.Contains(out, k) {
			t.Fatal("a secret survived the lowered match cap")
		}
	}
	if f[len(f)-1].Rule != RuleScanLimit {
		t.Fatalf("last finding %q, want %q", f[len(f)-1].Rule, RuleScanLimit)
	}
}

type fakeFS struct {
	links map[string]string
	wd    string
}

func (f fakeFS) EvalSymlinks(p string) (string, error) {
	if to, ok := f.links[p]; ok {
		return to, nil
	}
	return "", errors.New("not found")
}

func (f fakeFS) Getwd() (string, error) {
	if f.wd == "" {
		return "", errors.New("no working directory")
	}
	return f.wd, nil
}

func TestInjectedFileSystem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks, which Windows reserves for privileged users")
	}
	fsys := fakeFS{links: map[string]string{"/work/innocent.txt": "/home/dev/.aws/credentials", "/work/cfg": "/home/dev/.aws"}, wd: "/work"}
	r, err := New(Options{FS: fsys, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/work/innocent.txt", "innocent.txt", "/work/cfg/credentials"} {
		if _, ok := r.CredentialPath(p, "/home/dev"); !ok {
			t.Errorf("%s: a symlink into a credential store was missed", p)
		}
	}
	if _, ok := r.CredentialPath("cfg/not-yet", "/home/dev"); ok {
		t.Error("a missing file below the directory symlink matched")
	}
	if _, ok := r.CredentialPath("/work/plain.txt", "/home/dev"); ok {
		t.Error("a plain file matched")
	}
	noWD, err := New(Options{FS: fakeFS{}, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := noWD.CredentialPath("innocent.txt", "/home/dev"); ok {
		t.Error("without a working directory a relative plain name must not match")
	}
}

func TestInjectedEnvironmentLookup(t *testing.T) {
	env := map[string]string{"HOME": "/Users/lookup"}
	lookup := func(name string) (string, bool) { v, ok := env[name]; return v, ok }
	r, err := New(Options{Lookup: lookup, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := r.CredentialPath("/Users/lookup/.aws/credentials", ""); !ok || m.Rule != "aws-credentials" {
		t.Fatalf("home from the lookup: %+v %v", m, ok)
	}
	if _, ok := r.CredentialPath("/Users/lookup/notes.txt", ""); ok {
		t.Fatal("a plain file below the looked up home matched")
	}
	empty, err := New(Options{Lookup: func(string) (string, bool) { return "", false }, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := empty.CredentialPath("~/.aws/credentials", ""); !ok {
		t.Fatal("the tilde form matches without a home")
	}
}

func TestPlatformDecidesCaseFolding(t *testing.T) {
	if _, ok := trFold(true).CredentialPath("/HOME/dev/.AWS/Credentials", "/home/dev"); !ok {
		t.Error("a case-insensitive platform must fold case")
	}
	if _, ok := trFold(false).CredentialPath("/home/dev/.AWS/Credentials", "/home/dev"); ok {
		t.Error("a case-sensitive platform must not fold case")
	}
	r, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.platform == "" {
		t.Error("the platform defaults to the running one")
	}
}
