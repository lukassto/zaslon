package update

import (
	"errors"
	"strings"
	"testing"
)

func TestParseChecksums(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("B", 64)
	got, err := ParseChecksums([]byte(a + "  one.tar.gz\r\n\n" + b + " *two.zip\n" + a + "  one.tar.gz\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := got.Lookup("two.zip"); s != strings.ToLower(b) {
		t.Fatalf("two.zip = %q", s)
	}
	if _, ok := got.Lookup("three"); ok {
		t.Fatal("unexpected entry")
	}
}

func TestParseChecksumsRefusals(t *testing.T) {
	a := strings.Repeat("a", 64)
	for name, in := range map[string]string{
		"empty":         "",
		"short digest":  "abc  x\n",
		"not hex":       strings.Repeat("z", 64) + "  x\n",
		"one space":     a + " x\n",
		"path":          a + "  dir/x\n",
		"backslash":     a + `  ..\x` + "\n",
		"dotdot":        a + "  ..\n",
		"control char":  a + "  x\x01y\n",
		"conflict":      a + "  x\n" + strings.Repeat("b", 64) + "  x\n",
		"no name":       a + "  \n",
		"trailing junk": a + "  x\nhello\n",
	} {
		if _, err := ParseChecksums([]byte(in)); !errors.Is(err, ErrBadChecksums) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func FuzzParseChecksums(f *testing.F) {
	f.Add([]byte(strings.Repeat("a", 64) + "  zaslon_1.0.0_linux_amd64.tar.gz\n"))
	f.Add([]byte("\r\n\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sums, err := ParseChecksums(data)
		if err != nil {
			return
		}
		for name, sum := range sums {
			if !safeAssetName(name) || len(sum) != sha256Hex || sum != strings.ToLower(sum) {
				t.Fatalf("accepted %q -> %q", name, sum)
			}
		}
	})
}
