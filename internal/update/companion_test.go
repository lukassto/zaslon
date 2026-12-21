package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCompanionUpdatesFromTheSameRelease installs a second binary of the same
// tag with the same checks, from the same checksums file as the first one.
func TestCompanionUpdatesFromTheSameRelease(t *testing.T) {
	t.Parallel()
	f := newFixture(t, linux)
	mainChecksums := string(f.files["checksums.txt"])
	mainConfig := f.cfg

	f.cfg = f.cfg.Companion("zaslon-ui")
	f.target = filepath.Join(filepath.Dir(f.target), hostExe("zaslon-ui"))
	if err := os.WriteFile(f.target, []byte(oldBinary), 0o755); err != nil {
		t.Fatal(err)
	}
	f.publish()
	f.files["checksums.txt"] = append(f.files["checksums.txt"], []byte(mainChecksums)...)

	out, err := f.run("--yes")
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if got := f.targetContent(); got != newBinary {
		t.Fatalf("the companion was not replaced: %q", got)
	}
	if b, _ := os.ReadFile(f.target + ".bak"); string(b) != oldBinary {
		t.Fatalf("backup = %q", b)
	}
	for _, want := range []string{"zaslon-ui 1.0.0 to 1.2.0", "Signature    cosign"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	var verified bool
	for _, c := range f.runner.calls {
		if strings.Contains(c, "doctor") {
			t.Errorf("the companion has no doctor, but %q ran", c)
		}
		verified = verified || strings.Contains(c, "verify-blob")
	}
	if !verified {
		t.Errorf("the signature of the release was not verified: %v", f.runner.calls)
	}
	if mainConfig.Assets.Project != "zaslon" || !mainConfig.PostInstall.Enabled {
		t.Errorf("Companion changed the configuration it was called on: %+v", mainConfig.Assets)
	}
}

func TestCompanionNeedsItsOwnArchive(t *testing.T) {
	t.Parallel()
	f := newFixture(t, linux) // only the archive of zaslon is published
	f.cfg = f.cfg.Companion("zaslon-ui")
	if _, err := f.run("--yes"); err == nil {
		t.Fatal("a release without the companion archive was installed")
	}
}
