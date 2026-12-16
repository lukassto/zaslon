package text

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lukassto/zaslon/internal/popup/assets"
)

func TestNeutraliseMakesHiddenCharactersVisible(t *testing.T) {
	tests := map[string]string{
		"ls \u202egnp.exe\u202c": `ls <U+202E>gnp.exe<U+202C>`,
		"a\x1b[2Jb":              `a\x1b[2Jb`,
		"zero\u200bwidth":        `zero<U+200B>width`,
		"plain а":                "plain а",
		"nl\nx":                  `nl\x0ax`,
	}
	for in, want := range tests {
		if got := Neutralise(in); got != want {
			t.Errorf("Neutralise(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NeutraliseBlock("a\n\tb\x1b"); got != "a\n\tb\\x1b" {
		t.Errorf("NeutraliseBlock = %q", got)
	}
}

func TestCutMiddleAndNonASCII(t *testing.T) {
	if c := CutMiddle("short", 10, 3, 3); c.WasCut() || c.Head != "short" {
		t.Errorf("short text was cut: %+v", c)
	}
	c := CutMiddle(strings.Repeat("a", 20)+"END", 10, 4, 3)
	if !c.WasCut() || c.Head != "aaaa" || c.Tail != "END" || c.Omitted != 16 {
		t.Errorf("cut = %+v", c)
	}
	if CountNonASCII("abcаé") != 2 {
		t.Error("CountNonASCII")
	}
	if !utf8.ValidString(CutMiddle(strings.Repeat("é", 30), 10, 4, 4).Head) {
		t.Error("cut inside a character")
	}
}

func TestFormatFillsOnceAndKeepsUnknown(t *testing.T) {
	if got := Format("a {x} {y} {z}", "x", "{y}", "y", "2"); got != "a {y} 2 {z}" {
		t.Errorf("Format = %q", got)
	}
}

func catalog(t *testing.T) Catalog {
	t.Helper()
	c, err := LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDurationsAndLifetimes(t *testing.T) {
	c := catalog(t)
	for _, tc := range []struct {
		got, want string
	}{
		{c.Duration(60), "1 hour"},
		{c.Duration(120), "2 hours"},
		{c.Duration(30), "30 minutes"},
		{c.Duration(1), "1 minute"},
		{c.Lifetime(86400 * 14), "14 days"},
		{c.Lifetime(86400), "1 day"},
		{c.Lifetime(7200), "2 hours"},
		{c.Lifetime(90), "2 minutes"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

// TestEveryKeyTheCodeAsksForExists reads the Go sources of the popup, finds
// every T("key" call and checks the catalog has it. A missing key would show
// the key name in the window.
func TestEveryKeyTheCodeAsksForExists(t *testing.T) {
	c := catalog(t)
	call := regexp.MustCompile(`\bT\("([a-z_0-9]+)"`)
	root := ".."
	found := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for _, m := range call.FindAllStringSubmatch(string(raw), -1) {
			found++
			if !c.Has(m[1]) {
				t.Errorf("%s asks for the missing message key %q", path, m[1])
			}
		}
		return nil
	})
	if err != nil || found < 50 {
		t.Fatalf("walk: %v, found %d keys", err, found)
	}
}

func TestMessagesHaveNoDashesOrFootersOfTools(t *testing.T) {
	raw := string(assets.MessagesTOML)
	for _, bad := range []string{"\u2014", " \u2013 ", "Co-Authored"} {
		if strings.Contains(raw, bad) {
			t.Errorf("messages.toml contains %q", bad)
		}
	}
}
