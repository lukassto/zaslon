package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/rulestore"
)

const releaseVersion = "1.0.0"

// binaryAs builds the real binary with a release version, because a rules
// bundle is checked against the version of the binary that loads it.
func binaryAs(t *testing.T, v string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the go tool is not available")
	}
	name := filepath.Join(t.TempDir(), "zaslon")
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-ldflags", "-X github.com/lukassto/zaslon/internal/version.Version="+v, "-o", name, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return name
}

// bundleArchive packs the built-in sources as a bundle of a version, after edit.
func bundleArchive(t *testing.T, v string, edit func(map[string][]byte)) []byte {
	t.Helper()
	files, err := policy.BundleFiles(v, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(files)
	}
	raw, err := policy.BundleArchive(files, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestRulesBundleEndToEnd runs the real binary: a bundle in the state directory
// changes the verdict of the hook, `zaslon rules` reports it, and a bundle that
// was changed on disk leaves the built-in rules in force.
func TestRulesBundleEndToEnd(t *testing.T) {
	bin := binaryAs(t, releaseVersion) // before HOME moves, see newSandbox
	s := newSandbox(t)
	s.bin = bin
	call := s.pre("Bash", `{"command":"claude --settings /tmp/s.json -p x"}`)
	verdict := func() string {
		t.Helper()
		stdout, stderr, code := s.run(t, call, "hook", "pre")
		if code != 0 {
			t.Fatalf("hook exit %d: %s", code, stderr)
		}
		return decision(t, stdout)
	}
	if got := verdict(); got != "deny" {
		t.Fatalf("built-in verdict %q", got)
	}
	if out, _, code := s.run(t, "", "rules", "status"); code != 0 || !strings.Contains(out, "No rules bundle is installed") {
		t.Fatalf("status without bundle: %d %q", code, out)
	}

	// A signed release would be installed by `zaslon rules update`. The network
	// part is covered by the tests of internal/update and internal/cli, so the
	// archive is put into the store the way the command does.
	raw := bundleArchive(t, "1.2.0", func(f map[string][]byte) {
		f["packs/selfdisable.yaml"] = []byte(strings.Replace(string(f["packs/selfdisable.yaml"]),
			"id: selfdisable.nested-settings-untrusted\n    verdict: deny", "id: selfdisable.nested-settings-untrusted\n    verdict: ask", 1))
		rehashManifest(t, f)
	})
	store := rulestore.At(osfs.FS{}, s.stateDir(), releaseVersion, time.Now)
	if _, err := store.Install(raw); err != nil {
		t.Fatal(err)
	}
	if got := verdict(); got != "ask" {
		t.Fatalf("verdict with the bundle %q", got)
	}
	if out, _, code := s.run(t, "", "rules", "status"); code != 0 || !strings.Contains(out, "Rules bundle 1.2.0 is installed") {
		t.Errorf("status: %d %q", code, out)
	}
	if out, _, code := s.run(t, "", "rules", "list"); code != 0 || !strings.Contains(out, "selfdisable:") || !strings.Contains(out, "bundle 1.2.0") {
		t.Errorf("list: %d %q", code, out)
	}

	cur := filepath.Join(s.stateDir(), rulestore.DirName, "current.tar.gz")
	if err := os.WriteFile(cur, append(raw, 0), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := verdict(); got != "deny" {
		t.Fatalf("verdict with a changed bundle %q", got)
	}
	if out, _, _ := s.run(t, "", "rules", "status"); !strings.Contains(out, "cannot be used") {
		t.Errorf("status of a changed bundle: %q", out)
	}
}

// rehashManifest makes the manifest of an edited file set agree with its files.
func rehashManifest(t *testing.T, files map[string][]byte) {
	t.Helper()
	var m policy.Manifest
	if err := json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	m.Files = map[string]string{}
	for n, d := range files {
		if n != "manifest.json" {
			m.Files[n] = hexSum(d)
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files["manifest.json"] = raw
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
