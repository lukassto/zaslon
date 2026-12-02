package decode

import (
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strings"
	"testing"
	"unicode/utf16"
)

// bs is a backslash, kept apart so the escapes below are not read as source escapes.
const bs = "\\"

const needle = "token=hunter2hunter2"

func testDecoder(tb testing.TB) *Decoder {
	tb.Helper()
	d, err := Default()
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

// variants returns every decoded text of in.
func variants(tb testing.TB, in string) []Variant {
	tb.Helper()
	var out []Variant
	testDecoder(tb).Walk(in, func(v Variant) bool {
		out = append(out, v)
		return false
	})
	return out
}

func found(vs []Variant, want string) *Variant {
	for i := range vs {
		if strings.Contains(vs[i].Text, want) {
			return &vs[i]
		}
	}
	return nil
}

func utf16Bytes(s string, le, bom bool) string {
	var b []byte
	if bom {
		b = append(b, map[bool]string{true: bomLE, false: bomBE}[le]...)
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if le {
			b = append(b, byte(u), byte(u>>8))
		} else {
			b = append(b, byte(u>>8), byte(u))
		}
	}
	return string(b)
}

func TestWalkDecodesEveryForm(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte(needle))
	tests := []struct {
		name, in, codec string
	}{
		{"base64 padded", "x " + base64.StdEncoding.EncodeToString([]byte(needle+"!")) + " y", "base64"},
		{"base64 unpadded", base64.RawStdEncoding.EncodeToString([]byte(needle + "!")), "base64"},
		{"base64url", strings.NewReplacer("+", "-", "/", "_").Replace(base64.RawStdEncoding.EncodeToString([]byte(needle + "??>>"))), "base64"},
		{"base64 behind a glued prefix", "ab" + b64, "base64"},
		{"hex", hex.EncodeToString([]byte(needle)), "hex"},
		{"percent", "q=" + url.QueryEscape(needle+" more"), "percent"},
		{"html decimal", "&#116;&#111;&#107;&#101;&#110;=hunter2hunter2", "html"},
		{"html hex", "&#x74;oken=hunter2hunter2", "html"},
		{"unicode escapes", bs + "u0074oken=hunter2hunter2", "escape"},
		{"long unicode escape", bs + "U00000074oken=hunter2hunter2", "escape"},
		{"surrogate pair", "to" + bs + "ud83d" + bs + "ude00" + "ken=hunter2hunter2", "escape"},
		{"hex escapes", `\x74oken=hunter2hunter2`, "escape"},
		{"utf16 le", utf16Bytes(needle, true, false), "utf16"},
		{"utf16 be", utf16Bytes(needle, false, false), "utf16"},
		{"utf16 le bom", utf16Bytes(needle, true, true), "utf16"},
		{"utf16 be bom", utf16Bytes(needle, false, true), "utf16"},
		{"split quotes", `tok''en=hun""ter2hunter2`, "unquote"},
		{"plus joined", `"token="+"hunter2hunter2"`, "unquote"},
		{"line continuation", "tok\\\nen=hunter2hunter2", "unquote"},
		{"reversed", reverse(needle), "reverse"},
		{"zero width", "to\u200Bken=hunter2hunter2", "invisible"},
		{"tag characters", "t\U000E0041oken=hunter2hunter2", "invisible"},
		{"variation selectors", "to\uFE0F\uFE0Eken=hunter2hunter2", "invisible"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var v *Variant
			for _, c := range variants(t, tc.in) {
				if strings.Contains(c.Text, "ken=hunter2hunter2") && c.Codecs[0] == tc.codec {
					v = &c
					break
				}
			}
			if v == nil {
				t.Fatalf("no variant holds the decoded text of %q", tc.in)
			}
			if v.Start < 0 || v.End > len(tc.in) || v.Start >= v.End {
				t.Errorf("span [%d,%d) outside the input of %d bytes", v.Start, v.End, len(tc.in))
			}
		})
	}
}

func TestWalkNestsTwiceAndNoFurther(t *testing.T) {
	once := hex.EncodeToString([]byte(needle))
	twice := base64.StdEncoding.EncodeToString([]byte(once))
	v := found(variants(t, "data "+twice), "oken=hunter2")
	if v == nil || len(v.Codecs) != 2 {
		t.Fatalf("depth 2 not decoded: %+v", v)
	}
	if v.Start != len("data ") || v.End != len("data ")+len(twice) {
		t.Errorf("a nested variant must carry the outermost span, got [%d,%d)", v.Start, v.End)
	}
	thrice := base64.StdEncoding.EncodeToString([]byte(twice))
	if found(variants(t, thrice), "oken=hunter2") != nil {
		t.Error("depth 3 was decoded")
	}
}

func TestWalkIgnoresOrdinaryText(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.c2lnbmF0dXJlLWJ5dGVzLWhlcmU"
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="
	for name, in := range map[string]string{
		"sentence":  "The quick brown fox jumps over the lazy dog.",
		"git sha":   "commit 5f1d3c0a9b7e4d2f8a6c1b3e5d7f9a0c2e4b6d8f",
		"path":      "/usr/local/lib/python3.12/site-packages/numpy/core",
		"png":       png,
		"jwt":       jwt,
		"empty":     "",
		"emoji vs":  "thumbs \U0001F44D\uFE0F up",
		"url space": "https://example.invalid/a%20b/c",
	} {
		t.Run(name, func(t *testing.T) {
			for _, v := range variants(t, in) {
				// Variants may exist (a path decodes to something), but none of
				// them may carry the needle, and text with no span has none.
				if strings.Contains(v.Text, "token") {
					t.Errorf("unexpected variant %q", v.Text)
				}
			}
		})
	}
}

func TestWalkDropsBinaryDecodings(t *testing.T) {
	for _, v := range variants(t, "AAECAwQFBgcICQoLDA0ODxAREhMUFRYX") {
		if v.Codecs[0] == "base64" {
			t.Fatalf("binary decoding was handed out: %q", v.Text)
		}
	}
}

func TestWalkStopsWhenVisitHandlesAVariant(t *testing.T) {
	in := base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString([]byte(needle))))
	n := 0
	testDecoder(t).Walk(in, func(v Variant) bool {
		if v.Codecs[0] == "base64" {
			n++
		}
		return true
	})
	if n != 1 {
		t.Fatalf("a handled variant was decoded further: %d calls", n)
	}
}

func TestLimits(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	in := strings.Repeat(hex.EncodeToString([]byte("plain readable text here"))+" ", 50)
	count := func(c Config) int {
		d, err := New(c)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		d.Walk(in, func(Variant) bool { n++; return false })
		return n
	}
	if full := count(cfg); full < 50 {
		t.Fatalf("expected at least 50 variants, got %d", full)
	}
	few := cfg
	few.MaxAttempts = 3
	if got := count(few); got > 3 {
		t.Errorf("attempt bound ignored: %d", got)
	}
	small := cfg
	small.MaxDecodedBytes = 30
	if got := count(small); got > 2 {
		t.Errorf("byte bound ignored: %d", got)
	}
	short := cfg
	short.MaxScan = 10
	if got := count(short); got != 0 {
		t.Errorf("scan bound ignored: %d", got)
	}
	long := cfg
	long.MaxSpan = 8
	if got := count(long); got != 0 {
		t.Errorf("span bound ignored: %d", got)
	}
}

func TestWalkIsDeterministic(t *testing.T) {
	in := "a " + base64.StdEncoding.EncodeToString([]byte(needle)) + " " + hex.EncodeToString([]byte(needle)) + " %74oken"
	first := variants(t, in)
	for i := 0; i < 5; i++ {
		again := variants(t, in)
		if len(again) != len(first) {
			t.Fatal("variant count changed")
		}
		for j := range first {
			if again[j].Text != first[j].Text || again[j].Start != first[j].Start {
				t.Fatal("variant order changed")
			}
		}
	}
}

func TestNewRejectsBadData(t *testing.T) {
	base, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Config){
		"zero depth":      func(c *Config) { c.MaxDepth = 0 },
		"zero attempts":   func(c *Config) { c.MaxAttempts = 0 },
		"bad printable":   func(c *Config) { c.MinPrintable = 2 },
		"unknown codec":   func(c *Config) { c.Codecs = []string{"rot13"} },
		"missing pattern": func(c *Config) { c.Patterns = map[string]string{} },
		"bad pattern":     func(c *Config) { c.Patterns["percent"] = "(" },
		"bad range":       func(c *Config) { c.Invisible = [][2]int{{9, 3}} },
	} {
		t.Run(name, func(t *testing.T) {
			c := base
			c.Patterns = map[string]string{}
			for k, v := range base.Patterns {
				c.Patterns[k] = v
			}
			mutate(&c)
			if _, err := New(c); err == nil {
				t.Fatal("bad data accepted")
			}
		})
	}
}
