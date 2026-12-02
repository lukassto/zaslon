package app

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/canary/osdisk"
)

// realTestStore is a store on the real disk in a temporary directory.
func realTestStore(t *testing.T) *canary.Store {
	t.Helper()
	cfg, err := canary.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	formats, err := canary.DefaultFormats(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s, err := canary.NewStore(filepath.Join(t.TempDir(), "canary"), canary.Deps{FS: osdisk.Disk{}, Now: time.Now, Rand: rand.Reader}, cfg, formats)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
