//go:build !zaslon_bootstrap

package messages

import (
	"reflect"
	"testing"
)

func TestGeneratedLocalesEqualTheSources(t *testing.T) {
	want, err := SourceLocales()
	if err != nil {
		t.Fatal(err)
	}
	if got := generatedLocales(); !reflect.DeepEqual(got, want) {
		t.Fatal("generated_locales.go is stale, run `make generate`")
	}
}

// TestEnglishPathNeverLoadsALocale is the hook's guarantee in one test: the
// calls that the hook, the CLI and the logs make leave the translation tables
// unread, so their output cannot depend on a language.
func TestEnglishPathNeverLoadsALocale(t *testing.T) {
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range c.Keys() {
		c.Text(k, "n", "2", "calls", "3")
	}
	c.Text("no.such.key")
	if c.loc.byTag != nil {
		t.Fatal("Text loaded a translation table")
	}
	c.For("de").Text("ui.time.now")
	if c.loc.byTag == nil {
		t.Fatal("For did not load the translation table")
	}
}
