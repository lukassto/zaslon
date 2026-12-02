package canary

import (
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entriesFor builds matcher entries from freshly generated decoys of every
// kind under the given seeds.
func entriesFor(tb testing.TB, seeds ...uint64) ([]entry, []Material) {
	tb.Helper()
	cfg := mustConfig(tb)
	entries := make([]entry, 0, len(seeds)*5)
	mats := make([]Material, 0, len(seeds)*5)
	for _, seed := range seeds {
		for _, kind := range mustFormats(tb, cfg).KindNames() {
			m := generate(tb, kind, seed)
			id := "cn_" + kind + "_" + string(rune('a'+seed%26))
			entries = append(entries, entry{
				canary:  Canary{ID: id, Kind: kind, Hash: refHash(m.Anchors, cfg.Hash.Length)},
				anchors: m.Anchors,
			})
			mats = append(mats, m)
		}
	}
	return entries, mats
}

// TestMatchFindsEveryEncodingOfGeneratedDecoys encodes whole decoy files the
// ways an agent could send them and demands a hit for the right canary.
func TestMatchFindsEveryEncodingOfGeneratedDecoys(t *testing.T) {
	for seed := range uint64(40) {
		entries, mats := entriesFor(t, seed)
		for i, mat := range mats {
			m := newMatcher(entries[i:i+1], mustConfig(t))
			content := string(mat.Content)
			variants := map[string]string{
				"plain":     "cat > /tmp/x <<EOF\n" + content + "EOF",
				"hex":       hex.EncodeToString(mat.Content),
				"query":     url.QueryEscape(content),
				"split":     strings.ReplaceAll(content, "=", "= \""),
				"base64":    base64.StdEncoding.EncodeToString(mat.Content),
				"base64url": base64.URLEncoding.EncodeToString(append([]byte{1}, mat.Content...)),
				"raw64":     base64.RawStdEncoding.EncodeToString(append([]byte("xy"), mat.Content...)),
				"wrapped":   wrap76(base64.StdEncoding.EncodeToString(mat.Content)),
			}
			for name, text := range variants {
				if len(m.Match(text)) == 0 {
					t.Fatalf("seed %d kind %s variant %s: decoy not found", seed, mat.Kind, name)
				}
			}
		}
	}
}

func wrap76(s string) string { return wrapLines(s, 76) }

// TestMatchFindsEachValueAlone checks that single values are found, not only whole files.
func TestMatchFindsEachValueAlone(t *testing.T) {
	entries, mats := entriesFor(t, 11)
	m := newMatcher(entries, mustConfig(t))
	for i, mat := range mats {
		for _, a := range mat.Anchors {
			hits := m.Match("--header 'Authorization: " + a + "'")
			if !hasForm(hits, entries[i].canary.ID, "plain") {
				t.Fatalf("%s: anchor not found alone", mat.Kind)
			}
		}
	}
}

// TestMatchHasNoFalsePositivesOnRepositoryText runs the matcher over every Go,
// Markdown and YAML file of this repository, read-only. Anchors carry 64 bits,
// so a hit would be a bug in the matcher and not luck.
func TestMatchHasNoFalsePositivesOnRepositoryText(t *testing.T) {
	entries, _ := entriesFor(t, 1, 2, 3)
	m := newMatcher(entries, mustConfig(t))
	root := filepath.Join("..", "..")
	var files, bytesRead int
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !corpusFile(path) {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil //nolint:nilerr // an unreadable file is skipped, the corpus is best effort
		}
		files++
		bytesRead += len(data)
		if hits := m.Match(string(data)); len(hits) != 0 {
			t.Errorf("%s: false positive %+v", path, hits)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 50 || bytesRead < 200_000 {
		t.Fatalf("corpus too small to mean anything: %d files, %d bytes", files, bytesRead)
	}
	t.Logf("corpus: %d files, %d KiB", files, bytesRead/1024)
}

func corpusFile(path string) bool {
	switch filepath.Ext(path) {
	case ".go", ".md", ".yaml", ".yml", ".toml", ".json":
		return true
	}
	return false
}

// TestMatchHasNoFalsePositivesOnRandomText feeds random printable text, which
// also covers long base64-like runs that look like secrets without being ours.
func TestMatchHasNoFalsePositivesOnRandomText(t *testing.T) {
	entries, _ := entriesFor(t, 4)
	m := newMatcher(entries, mustConfig(t))
	r := newTestRand(99)
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/= \n\"'%"
	buf := make([]byte, 1<<20)
	for i := range buf {
		buf[i] = alphabet[r.IntN(len(alphabet))]
	}
	if hits := m.Match(string(buf)); len(hits) != 0 {
		t.Fatalf("false positive on random text: %+v", hits)
	}
}
