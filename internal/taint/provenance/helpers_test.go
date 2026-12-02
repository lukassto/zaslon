package provenance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// newTracker opens a tracker in a fresh private state directory.
func newTracker(t *testing.T) (*Tracker, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if _, err := taint.Open(dir); err != nil {
		t.Fatal(err)
	}
	tr, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return tr, dir
}

func newExtractor(t *testing.T) *Extractor {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	x, err := NewExtractor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func raw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sessionFile(session string) string { return taint.SessionID(session) }
