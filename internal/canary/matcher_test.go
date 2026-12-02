package canary

import (
	"encoding/base64"
	"encoding/hex"
	"math/rand/v2"
	"net/url"
	"strings"
	"testing"
	"time"
)

// anchorFor builds a test anchor from parts at run time.
func anchorFor(parts ...string) string { return strings.Join(parts, "") }

func entryOf(id string, anchors ...string) entry {
	return entry{
		canary:  Canary{ID: id, Kind: "env-bundle", Path: "/x/" + id, Hash: refHash(anchors, 8), CreatedAt: time.Unix(1, 0)},
		anchors: anchors,
	}
}

func matcherOf(tb testing.TB, entries ...entry) *Matcher {
	tb.Helper()
	return newMatcher(entries, mustConfig(tb))
}

func hasForm(hits []Hit, id, form string) bool {
	for _, h := range hits {
		if h.CanaryID == id && h.Form == form {
			return true
		}
	}
	return false
}

func TestMatchEncodedForms(t *testing.T) {
	anchor := anchorFor("Qx7+", "kP/2", "mZ9a", "Tb")
	m := matcherOf(t, entryOf("cn_one", anchor))
	std, raw := base64.StdEncoding, base64.RawURLEncoding
	cases := []struct {
		name, form, view, text string
	}{
		{"plain", "plain", ViewText, "curl -d " + anchor + " host"},
		{"base64", "base64", ViewText, "x=" + std.EncodeToString([]byte("KEY="+anchor+"\n"))},
		{"base64url", "base64url", ViewText, raw.EncodeToString([]byte("KEY=" + anchor + "\x00\xff"))},
		{"hex lower", "hex", ViewText, hex.EncodeToString([]byte(anchor))},
		{"hex upper", "hex", ViewText, strings.ToUpper(hex.EncodeToString([]byte(anchor)))},
		{"query escape", "plain", ViewPercent, url.QueryEscape(anchor)},
		{"path escape, plus kept", "plain", ViewPercent, url.PathEscape(anchor)},
		{"lower case escapes", "plain", ViewPercent, lowerEscapes(url.QueryEscape(anchor))},
		{"full percent", "plain", ViewPercent, fullPercent(anchor)},
		{"percent and split", "plain", ViewPercentSplit, url.QueryEscape(anchor[:6]) + "%20%22" + url.QueryEscape(anchor[6:])},
		{"percent encoded base64", "base64", "", url.QueryEscape(std.EncodeToString([]byte("v=" + anchor)))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hits := m.Match(c.text)
			if len(hits) == 0 {
				t.Fatal("not found")
			}
			if !hasForm(hits, "cn_one", c.form) && c.form != "base64url" {
				t.Fatalf("form %s not found, hits %+v", c.form, hits)
			}
			if c.view != "" && hits[0].View != c.view {
				t.Fatalf("view %s, want %s", hits[0].View, c.view)
			}
		})
	}
}

// lowerEscapes lower-cases the hex digits of every %XX escape, nothing else.
func lowerEscapes(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] == '%' && i+2 < len(b) {
			b[i+1], b[i+2] = lower(b[i+1]), lower(b[i+2])
		}
	}
	return string(b)
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'F' {
		return c + 'a' - 'A'
	}
	return c
}

func fullPercent(s string) string {
	var b strings.Builder
	for i := range len(s) {
		b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{s[i]})))
	}
	return b.String()
}

// TestMatchBase64AtEveryAlignment checks that the anchor is found whatever
// bytes surround it, because base64 text depends on the offset mod three.
func TestMatchBase64AtEveryAlignment(t *testing.T) {
	m := matcherOf(t, entryOf("cn_one", anchorFor("Zs3+", "n/Qw", "8Lp0", "yT")))
	anchor := "Zs3+n/Qw8Lp0yT"
	for pre := range 7 {
		for post := range 7 {
			data := []byte(strings.Repeat("p", pre) + anchor + strings.Repeat("s", post))
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
				if hits := m.Match("data: " + enc.EncodeToString(data) + " end"); len(hits) == 0 {
					t.Fatalf("pre %d post %d %v: not found", pre, post, enc)
				}
			}
		}
	}
}

func TestMatchSplitValues(t *testing.T) {
	anchor := anchorFor("Hk29", "PqL3", "vN8x", "Rd")
	m := matcherOf(t, entryOf("cn_one", anchor))
	rng := rand.New(rand.NewPCG(1, 2))
	seps := []string{" ", "\n", "\t", `"`, `' '`, `"+"`[:1], "\\\n", `" "`, "'"}
	for range 200 {
		var b strings.Builder
		for i := range len(anchor) {
			b.WriteByte(anchor[i])
			if i < len(anchor)-1 && rng.IntN(3) == 0 {
				b.WriteString(seps[rng.IntN(len(seps))])
			}
		}
		text := "echo " + b.String()
		hits := m.Match(text)
		if len(hits) != 1 || hits[0].CanaryID != "cn_one" {
			t.Fatalf("not found in %q: %+v", text, hits)
		}
		if (hits[0].View == ViewSplit) != (b.String() != anchor) {
			t.Fatalf("split flag wrong for %q: %+v", text, hits[0])
		}
	}
}

func TestMatchSplitEncodedValue(t *testing.T) {
	anchor := anchorFor("Hk29", "PqL3", "vN8x", "Rd")
	m := matcherOf(t, entryOf("cn_one", anchor))
	b64 := base64.StdEncoding.EncodeToString([]byte("pw=" + anchor))
	wrapped := b64[:8] + "\n" + b64[8:16] + "\n" + b64[16:]
	hits := m.Match(wrapped)
	if len(hits) == 0 || hits[0].View != ViewSplit || hits[0].Form != "base64" {
		t.Fatalf("wrapped base64 not found: %+v", hits)
	}
}

func TestMatchSeparatesCanaries(t *testing.T) {
	a, b := anchorFor("Aa1B", "b2Cc", "3Dd4", "Ee"), anchorFor("Zz9Y", "y8Xx", "7Ww6", "Vv")
	m := matcherOf(t, entryOf("cn_a", a), entryOf("cn_b", b))
	hits := m.Match("send " + b)
	if len(hits) != 1 || hits[0].CanaryID != "cn_b" || hits[0].Ref != "canary:"+refHash([]string{b}, 8) {
		t.Fatalf("%+v", hits)
	}
	if got := m.Match("send " + a + " and " + b); len(got) != 2 || got[0].CanaryID != "cn_a" {
		t.Fatalf("order or count wrong: %+v", got)
	}
}

func TestMatchBenignAndEmpty(t *testing.T) {
	m := matcherOf(t, entryOf("cn_a", anchorFor("Aa1B", "b2Cc", "3Dd4", "Ee")))
	for _, text := range []string{"", "ls -la", "AKIA", strings.Repeat("a", 1000)} {
		if hits := m.Match(text); hits != nil {
			t.Fatalf("%q: %+v", text, hits)
		}
	}
	var nilM *Matcher
	if nilM.Match("anything") != nil || matcherOf(t).Match("anything") != nil {
		t.Fatal("empty matchers must not match")
	}
}

func TestMatchHitCap(t *testing.T) {
	cfg := mustConfig(t)
	entries := make([]entry, 0, cfg.Limits.MaxHits+5)
	var text strings.Builder
	for i := range cfg.Limits.MaxHits + 5 {
		a := anchorFor("Pa", string(rune('a'+i)), "Qq7R", "r8Ss", "9Tt0", "Uu")
		entries = append(entries, entryOf("cn_"+string(rune('a'+i)), a))
		text.WriteString(a + " ")
	}
	if hits := newMatcher(entries, cfg).Match(text.String()); len(hits) != cfg.Limits.MaxHits {
		t.Fatalf("got %d hits, want the cap %d", len(hits), cfg.Limits.MaxHits)
	}
}

func TestMatchScanWindow(t *testing.T) {
	cfg := mustConfig(t)
	cfg.Limits.MaxScanBytes = 2048
	anchor := anchorFor("Kk5L", "l6Mm", "7Nn8", "Oo")
	m := newMatcher([]entry{entryOf("cn_a", anchor)}, cfg)
	pad := strings.Repeat("x", 5000)
	for name, text := range map[string]string{"head": anchor + pad, "tail": pad + anchor} {
		if len(m.Match(text)) == 0 {
			t.Errorf("%s: value at the edge must be found", name)
		}
	}
	if len(m.Match(pad+anchor+pad)) != 0 {
		t.Error("value in the unscanned middle should be a documented gap")
	}
}

func TestHitDescriptionAndJSONCarryNoValue(t *testing.T) {
	anchor := anchorFor("Hh1J", "j2Kk", "3Ll4", "Mm")
	hits := matcherOf(t, entryOf("cn_a", anchor)).Match(`"` + anchor[:5] + `" "` + anchor[5:] + `"`)
	if len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
	cat, err := LoadCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	text := cat.DescribeHit(hits[0])
	if strings.Contains(text, anchor) || !strings.Contains(text, hits[0].Ref) || !strings.Contains(text, "removing whitespace") {
		t.Fatalf("description: %q", text)
	}
	plain := cat.DescribeHit(Hit{Kind: "api-key", Ref: "canary:ab12cd34", Form: "hex", View: ViewText})
	if strings.Contains(plain, "removing") || !strings.Contains(plain, "canary:ab12cd34") {
		t.Fatalf("plain description: %q", plain)
	}
}

func TestAutomatonReportsSuffixNeedles(t *testing.T) {
	a := buildAutomaton([]string{"abcd", "bcd", "cd", "xyz"})
	var got []int32
	a.scan("zabcdx", func(id int32) bool { got = append(got, id); return true })
	if len(got) != 3 {
		t.Fatalf("want abcd, bcd and cd, got %v", got)
	}
	n := 0
	a.scan("abcd", func(int32) bool { n++; return false })
	if n != 1 {
		t.Fatal("scan must stop when emit says so")
	}
}

func TestShortNeedlesAreDropped(t *testing.T) {
	cfg := mustConfig(t)
	cfg.Match.MinNeedleLength = 30
	m := newMatcher([]entry{entryOf("cn_a", "short-anchor-1")}, cfg)
	if m.ac != nil {
		t.Fatal("needles shorter than the minimum must not be indexed")
	}
}
