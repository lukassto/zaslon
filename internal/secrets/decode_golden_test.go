package secrets

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf16"
)

// backslash is kept apart so the escape forms below survive any editor or
// tool that rewrites source escapes.
const backslash = "\\"

// decodeAttackCases are secrets hidden behind encodings that the decoders
// undo, each with its benign twin. A case with a secret must lose the secret
// and its encoded form; a benign twin must pass through unchanged.
func decodeAttackCases() []golden {
	key := cat("AK", "IA", rnd(41, alphaUpper32, 16))
	gh := cat("gh", "p_", rnd(42, alphaAlnum, 36))
	enc := func(name, form string, want ...string) golden {
		return golden{name, func() (string, []string) { return "value: " + form + " end", []string{form, key} }, want}
	}
	cases := []golden{
		enc("decode-base64-padded", base64.StdEncoding.EncodeToString([]byte("k="+key+"!")), "aws-access-token"),
		enc("decode-base64-unpadded", base64.RawStdEncoding.EncodeToString([]byte("k="+key+"!")), "aws-access-token"),
		enc("decode-base64url", base64.RawURLEncoding.EncodeToString([]byte("k=" + key + "\xff\xfe")[:len(key)+3]), "aws-access-token"),
		enc("decode-hex", hex.EncodeToString([]byte(key)), "aws-access-token"),
		enc("decode-hex-upper", strings.ToUpper(hex.EncodeToString([]byte(key))), "aws-access-token"),
		enc("decode-percent", percentAll(key), "aws-access-token"),
		enc("decode-html-decimal", entities(key, "&#%d;"), "aws-access-token"),
		enc("decode-html-hex", entities(key, "&#x%X;"), "aws-access-token"),
		enc("decode-hex-escapes", escapes(key, backslash+"x%02x"), "aws-access-token"),
		enc("decode-unicode-escapes", escapes(key, backslash+"u%04x"), "aws-access-token"),
		enc("decode-long-unicode-escapes", escapes(key, backslash+"U%08x"), "aws-access-token"),
		enc("decode-utf16-le", wide(key, true, false), "aws-access-token"),
		enc("decode-utf16-be", wide(key, false, false), "aws-access-token"),
		enc("decode-utf16-le-bom", wide(key, true, true), "aws-access-token"),
		enc("decode-utf16-be-bom", wide(key, false, true), "aws-access-token"),
		enc("decode-split-quotes", key[:6]+"''"+key[6:12]+`""`+key[12:], "aws-access-token"),
		enc("decode-plus-joined", `"`+key[:8]+`" + "`+key[8:]+`"`, "aws-access-token"),
		enc("decode-reversed", reverseString(key), "aws-access-token"),
		enc("decode-zero-width", key[:5]+"\u200B"+key[5:10]+"\u2060"+key[10:], "aws-access-token"),
		enc("decode-tag-characters", key[:7]+"\U000E0041"+key[7:], "aws-access-token"),
		enc("decode-variation-selectors", key[:7]+"\uFE0F\uFE0E"+key[7:], "aws-access-token"),
		enc("decode-base64-of-hex", base64.StdEncoding.EncodeToString([]byte(hex.EncodeToString([]byte(key)))), "aws-access-token"),
		enc("decode-base64-of-percent", base64.StdEncoding.EncodeToString([]byte(percentAll(key))), "aws-access-token"),
		{"decode-token-in-assignment", func() (string, []string) {
			form := base64.StdEncoding.EncodeToString([]byte("GITHUB_TOKEN=" + gh))
			return "echo " + form + " | base64 -d", []string{form, gh}
		}, []string{"github-pat"}},
		{"decode-two-spans", func() (string, []string) {
			a := hex.EncodeToString([]byte(key))
			b := percentAll(key)
			return a + "\n" + b, []string{a, b, key}
		}, []string{"aws-access-token", "aws-access-token"}},
		// Benign twins: encoded text that holds no secret stays readable.
		{"decode-benign-png", plain("data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="), nil},
		{"decode-benign-sentence-base64", plain("note " + base64.StdEncoding.EncodeToString([]byte("meeting moved to thursday afternoon, bring slides"))), nil},
		{"decode-benign-jwt-shape", plain("jwt-like " + jwtShape()), nil},
		{"decode-benign-hex-text", plain("bytes " + hex.EncodeToString([]byte("hello world, this is plain text"))), nil},
		{"decode-benign-percent-url", plain("https://example.test/a%20b/c%2Fd?q=caf%C3%A9"), nil},
		{"decode-benign-entities", plain("a &amp; b &lt;tag&gt; &#169; 2026 &quot;quoted&quot;"), nil},
		{"decode-benign-escapes", plain("line one" + backslash + "nline two" + backslash + "t" + backslash + "u00e9 " + backslash + "x41"), nil},
		{"decode-benign-utf16", plain(wide("ordinary text in utf sixteen", true, true)), nil},
		{"decode-benign-quotes", plain(`say "hello" + "world" and it''s fine`), nil},
		{"decode-benign-emoji-selector", plain("thumbs \U0001F44D\uFE0F and zwj \U0001F468\u200D\U0001F469"), nil},
		{"decode-benign-reversed-word", plain("elbatpyrcnu2 si siht"), nil},
		{"decode-benign-sha256", plain(rnd(43, alphaHex, 64)), nil},
	}
	return cases
}

func percentAll(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		fmt.Fprintf(&b, "%%%02X", s[i])
	}
	return b.String()
}

func entities(s, format string) string {
	var b strings.Builder
	for _, r := range s {
		fmt.Fprintf(&b, format, r)
	}
	return b.String()
}

func escapes(s, format string) string {
	var b strings.Builder
	for _, r := range s {
		fmt.Fprintf(&b, format, r)
	}
	return b.String()
}

func wide(s string, le, bom bool) string {
	var b []byte
	if bom && le {
		b = append(b, 0xff, 0xfe)
	}
	if bom && !le {
		b = append(b, 0xfe, 0xff)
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

func reverseString(s string) string {
	rs := []rune(s)
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	return string(rs)
}

// jwtShape is two base64url parts that look like a token but whose payload
// holds no secret. It has no signature part, which the jwt rule requires.
func jwtShape() string {
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	body := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"demo","iat":1700000000}`))
	return head + "." + body
}
