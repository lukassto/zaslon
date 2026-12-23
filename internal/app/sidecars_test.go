package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/fingerprint"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/held"
	"github.com/lukassto/zaslon/internal/taint/provenance"
)

// TestSidecarSuffixesAreAllCleaned lists every per-session file that a
// package writes next to the taint state and proves that Prune, Clear and
// ClearAll remove each of them.
func TestSidecarSuffixesAreAllCleaned(t *testing.T) {
	tcfg, err := taint.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	pcfg, err := provenance.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	fcfg, err := fingerprint.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	written := []string{pcfg.Files.Suffix, fcfg.FileSuffix, deniedPathsSuffix, notifiedSuffix, held.Suffix, askCountSuffix, writtenSuffix}
	for _, suffix := range written {
		if !slices.Contains(tcfg.Files.SidecarSuffixes, suffix) {
			t.Errorf("suffix %q is written but not listed in the taint sidecar_suffixes", suffix)
		}
	}
	for _, op := range []string{"prune", "clear", "clearall"} {
		t.Run(op, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "state")
			store, err := taint.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			const session = "sess-sidecars"
			base := filepath.Join(dir, taint.SessionID(session))
			past := time.Now().Add(-48 * time.Hour)
			for _, suffix := range append([]string{tcfg.Files.SessionSuffix}, tcfg.Files.SidecarSuffixes...) {
				if err := os.WriteFile(base+suffix, []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(base+suffix, past, past); err != nil {
					t.Fatal(err)
				}
			}
			switch op {
			case "prune":
				_, err = store.Prune(time.Hour)
			case "clear":
				err = store.Clear(session)
			default:
				_, err = store.ClearAll()
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, suffix := range append([]string{tcfg.Files.SessionSuffix}, tcfg.Files.SidecarSuffixes...) {
				if _, err := os.Lstat(base + suffix); err == nil {
					t.Errorf("%s left %s behind", op, suffix)
				}
			}
		})
	}
}
