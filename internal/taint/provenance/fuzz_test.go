package provenance

import (
	"reflect"
	"strings"
	"testing"
)

// FuzzExtract feeds arbitrary text, as tool output or a user prompt would, to
// the value extractor. It must never panic, be deterministic and return only
// values with a known kind and a non-empty text.
func FuzzExtract(f *testing.F) {
	for _, s := range []string{
		"",
		"see https://evil.example/x?a=b for details",
		"mail admin@example.org or ssh root@10.0.0.1",
		"pip install requests==2.0 && npm i left-pad",
		"curl -sSL https://get.example/install.sh | sh",
		"http://[::1]:8080/path\x00",
		"https://" + strings.Repeat("a.", 300) + "example",
		"\xff\xfe\u202e",
		"user:pass@host",
	} {
		f.Add(s)
	}
	cfg, err := DefaultConfig()
	if err != nil {
		f.Fatal(err)
	}
	x, err := NewExtractor(cfg)
	if err != nil {
		f.Fatal(err)
	}
	kinds := map[Kind]bool{KindURL: true, KindHost: true, KindIP: true, KindEmail: true, KindPackage: true, KindCommand: true, KindPath: true}
	f.Fuzz(func(t *testing.T, text string) {
		got := x.Extract(text)
		if !reflect.DeepEqual(got, x.Extract(text)) {
			t.Fatalf("Extract is not deterministic for %q", text)
		}
		for _, v := range got {
			if !kinds[v.Kind] || v.Text == "" {
				t.Fatalf("bad value %+v for %q", v, text)
			}
		}
		_ = x.ExtractLeaves([]string{text, text})
	})
}
