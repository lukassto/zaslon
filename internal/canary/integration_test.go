package canary_test

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/canary/osdisk"
)

// realStore wires the store to the real disk, the way the composition root does.
func realStore(t *testing.T, state string) *canary.Store {
	t.Helper()
	cfg, err := canary.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	formats, err := canary.DefaultFormats(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s, err := canary.NewStore(state, canary.Deps{FS: osdisk.Disk{}, Now: time.Now, Rand: rand.Reader}, cfg, formats)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRealDiskLifecycle(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "project")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "state", "canary")
	s := realStore(t, state)

	c, err := s.Plant(canary.Spec{Kind: "env-bundle", Dir: work})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(c.Path)
	if err != nil || !strings.Contains(string(body), "DATABASE_URL=") {
		t.Fatalf("decoy: %v", err)
	}
	if runtime.GOOS != "windows" {
		assertMode(t, c.Path, 0o600)
		assertMode(t, state, 0o700)
		assertMode(t, filepath.Join(state, c.ID+".json"), 0o600)
	}
	if _, ok, err := s.Check(c.Path); !ok || err != nil {
		t.Fatalf("check: %v %v", ok, err)
	}
	if hits, err := s.Match("export X=" + strings.TrimSpace(strings.Split(string(body), "\n")[2])); err != nil || len(hits) == 0 {
		t.Fatalf("match: %v %v", hits, err)
	}
	if _, err := s.Plant(canary.Spec{Kind: "env-bundle", Dir: work}); !canary.Is(err, canary.IDPlantRegistered) {
		t.Fatalf("second plant: %v", err)
	}
	r, err := s.Remove(c.ID)
	if err != nil || r.File != canary.FileRemoved {
		t.Fatalf("remove: %+v %v", r, err)
	}
	if _, err := os.Stat(c.Path); !os.IsNotExist(err) {
		t.Fatal("decoy still exists")
	}
	ignore, _ := os.ReadFile(filepath.Join(work, ".gitignore"))
	if strings.Contains(string(ignore), ".env.local") {
		t.Fatalf("ignore entry not removed: %q", ignore)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != want {
		t.Fatalf("%s: mode %v, want %o (%v)", path, fi.Mode().Perm(), want, err)
	}
}

func TestRealDiskRefusesSymlinksAndUnsafeState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks and modes differ")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	work := filepath.Join(root, "w")
	secret := filepath.Join(root, "precious")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(work, ".env.local")); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "state")
	s := realStore(t, state)
	if _, err := s.Plant(canary.Spec{Kind: "env-bundle", Dir: work}); !canary.Is(err, canary.IDPlantExists) {
		t.Fatalf("symlink: %v", err)
	}
	if got, _ := os.ReadFile(secret); string(got) != "precious" {
		t.Fatal("a file behind a symlink was overwritten")
	}
	if _, err := s.Plant(canary.Spec{Kind: "api-key", Dir: work}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0o777); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); !canary.Is(err, canary.IDRegistryDir) {
		t.Fatalf("world writable state directory: %v", err)
	}
}
