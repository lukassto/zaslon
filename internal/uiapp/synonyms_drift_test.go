package uiapp

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

// The fake server of the page tests keeps its own copy of the synonym table, so
// that the pages rank like the real server. This test fails when the two
// copies differ, so a change to uiapp.yaml has to reach the fake as well.
func TestFakeSearchKeepsTheSynonymTableOfTheServer(t *testing.T) {
	t.Parallel()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join("..", "..", "ui", "api", "fake-search.js"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := fakeSynonyms(string(src))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cfg.Search.Synonyms) {
		t.Errorf("ui/api/fake-search.js FAKE_SYNONYMS differs from search.synonyms in internal/uiapp/data/uiapp.yaml\nfake:   %v\nserver: %v", got, cfg.Search.Synonyms)
	}
}

var (
	fakeTable = regexp.MustCompile(`(?s)FAKE_SYNONYMS\s*=\s*Object\.freeze\(\{(.*?)\}\);`)
	fakeEntry = regexp.MustCompile(`([A-Za-z0-9_]+):\s*\[([^\]]*)\]`)
	fakeWord  = regexp.MustCompile(`'([^']*)'`)
)

// fakeSynonyms reads the table out of the JavaScript source. The file keeps it
// as a plain object literal of word to list of words, which is all this reads.
func fakeSynonyms(js string) (map[string][]string, error) {
	m := fakeTable.FindStringSubmatch(js)
	if m == nil {
		return nil, os.ErrNotExist
	}
	out := map[string][]string{}
	for _, e := range fakeEntry.FindAllStringSubmatch(m[1], -1) {
		words := []string{}
		for _, w := range fakeWord.FindAllStringSubmatch(e[2], -1) {
			words = append(words, w[1])
		}
		out[e[1]] = words
	}
	return out, nil
}

func TestFakeSynonymReaderSeesADifference(t *testing.T) {
	t.Parallel()
	a, err := fakeSynonyms("export const FAKE_SYNONYMS = Object.freeze({ a: ['b', 'c'], d: ['e'] });")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"a": {"b", "c"}, "d": {"e"}}
	if !reflect.DeepEqual(a, want) {
		t.Fatalf("got %v", a)
	}
	if _, err := fakeSynonyms("nothing here"); err == nil {
		t.Fatal("a file without the table must fail")
	}
}
