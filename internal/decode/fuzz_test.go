package decode

import (
	"encoding/base64"
	"strings"
	"testing"
)

// FuzzDecode checks what must hold for any input: no panic, spans inside the
// input, bounded decoded volume and the same answer twice.
func FuzzDecode(f *testing.F) {
	for _, s := range []string{
		"", "%", "%4", "&#", "&#x;", `\u`, `\ud83d`, `\ud83d\u`, `\x`, "\xff\xfe", "\xfe\xff\x00", "a\x00b\x00c\x00d\x00e\x00f\x00g\x00h\x00",
		base64.StdEncoding.EncodeToString([]byte(needle)), "''", `"a"+"`, "\u200B", "\U000E0041", strings.Repeat("A", 70),
		strings.Repeat("%41", 40), strings.Repeat("&amp;", 40), strings.Repeat("\\x41", 40),
	} {
		f.Add(s)
	}
	d, err := Default()
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, in string) {
		var first []string
		total := 0
		d.Walk(in, func(v Variant) bool {
			if v.Start < 0 || v.End > len(in) || v.Start >= v.End || len(v.Codecs) == 0 {
				t.Fatalf("invalid variant span [%d,%d) of %d bytes", v.Start, v.End, len(in))
			}
			total += len(v.Text)
			first = append(first, v.Text)
			return false
		})
		if total > d.cfg.MaxDecodedBytes+len(in)+d.cfg.MaxSpan {
			t.Fatalf("decoded %d bytes from %d", total, len(in))
		}
		i := 0
		d.Walk(in, func(v Variant) bool {
			if i >= len(first) || first[i] != v.Text {
				t.Fatal("not deterministic")
			}
			i++
			return false
		})
	})
}
