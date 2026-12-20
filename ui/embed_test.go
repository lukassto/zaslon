package ui

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
)

// moduleRef matches the relative module paths of static and dynamic imports.
var moduleRef = regexp.MustCompile(`(?:from|import\()\s*'(\.[^']+)'`)

// TestEmbedCoversTheModuleGraph follows every relative import from the entry
// file the index loads. The node tests read the folder from disk, so a folder
// that is missing from the go:embed line would only show up in a browser.
func TestEmbedCoversTheModuleGraph(t *testing.T) {
	index, err := fs.ReadFile(Files, "index.html")
	if err != nil {
		t.Fatalf("index.html is not embedded: %v", err)
	}
	entry := regexp.MustCompile(`<script[^>]*src="([^"]+)"`).FindStringSubmatch(string(index))
	if entry == nil {
		t.Fatal("index.html loads no script")
	}
	seen := map[string]bool{}
	queue := []string{entry[1]}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		src, err := fs.ReadFile(Files, name)
		if err != nil {
			t.Errorf("%s is imported but not embedded: %v", name, err)
			continue
		}
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		for _, m := range moduleRef.FindAllStringSubmatch(string(src), -1) {
			queue = append(queue, path.Join(path.Dir(name), m[1]))
		}
	}
	if len(seen) < 50 {
		t.Errorf("the module graph has only %d files, the walk is not following imports", len(seen))
	}
}

// TestIndexNamesAnEmbeddedIcon keeps the tab icon served: a browser that finds
// no icon link asks for /favicon.ico and gets a 404.
func TestIndexNamesAnEmbeddedIcon(t *testing.T) {
	index, err := fs.ReadFile(Files, "index.html")
	if err != nil {
		t.Fatalf("index.html is not embedded: %v", err)
	}
	icon := regexp.MustCompile(`<link rel="icon" href="([^"]+)"`).FindStringSubmatch(string(index))
	if icon == nil {
		t.Fatal("index.html names no icon")
	}
	svg, err := fs.ReadFile(Files, icon[1])
	if err != nil {
		t.Fatalf("%s is named but not embedded: %v", icon[1], err)
	}
	for _, want := range []string{"prefers-color-scheme:dark", "#fff", "#000"} {
		if !strings.Contains(string(svg), want) {
			t.Errorf("%s lacks %q: the icon must show on dark and light tab bars", icon[1], want)
		}
	}
	if !strings.Contains(string(index), "<title>Zaslon Dashboard</title>") {
		t.Error("the page title is not Zaslon Dashboard")
	}
}

// TestBrandLockupIsTheAsset keeps the lockup that the About page shows byte for byte the one in assets/, so the
// dashboard and the README never drift apart.
func TestBrandLockupIsTheAsset(t *testing.T) {
	embedded, err := fs.ReadFile(Files, "brand/lockup-black.svg")
	if err != nil {
		t.Fatalf("the lockup is not embedded: %v", err)
	}
	source, err := os.ReadFile("../assets/10-stack-lockup-black.svg")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(embedded, source) {
		t.Error("ui/brand/lockup-black.svg differs from assets/10-stack-lockup-black.svg: copy the asset again")
	}
}
