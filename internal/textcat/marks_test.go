package textcat

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const marksYAML = `
outer: "Problems: {items}."
item: "{name} is missing"
plain: "nothing to fill in here"
`

func marksCatalog(t *testing.T) *Catalog {
	t.Helper()
	return MustParse([]byte(marksYAML), nil)
}

// TestMarkedTextDecodesToTheEnglishText is the proof that the marked path adds
// nothing to the English wording: every text, nested ones included, comes back
// as the sentence that the plain catalogue renders.
func TestMarkedTextDecodesToTheEnglishText(t *testing.T) {
	t.Parallel()
	c := marksCatalog(t)
	m := c.Marked()
	plain := c.Text("outer", "items", c.Text("item", "name", "a")+"; "+c.Text("item", "name", "b"))
	marked := m.Text("outer", "items", m.Text("item", "name", "a")+"; "+m.Text("item", "name", "b"))
	if marked == plain {
		t.Fatal("marked text equals the plain text")
	}
	if got := c.Decode(marked, nil); got != plain {
		t.Errorf("decoded = %q, want %q", got, plain)
	}
	if got := c.Decode(m.Text("plain"), nil); got != c.Text("plain") {
		t.Errorf("no parameter: %q", got)
	}
}

func TestDecodeUsesTheOtherTemplatesAndFallsBack(t *testing.T) {
	t.Parallel()
	c := marksCatalog(t)
	m := c.Marked()
	text := m.Text("outer", "items", m.Text("item", "name", "x")+"; "+m.Text("plain"))
	other := func(id string) (string, bool) {
		switch id {
		case "outer":
			return "Probleme: {items}.", true
		case "item":
			return "{name} fehlt", true
		}
		return "", false // plain stays English
	}
	want := "Probleme: x fehlt; nothing to fill in here."
	if got := c.Decode(text, other); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDecodeKeepsPlainTextAndSurvivesBrokenMarks(t *testing.T) {
	t.Parallel()
	c := marksCatalog(t)
	m := c.Marked()
	whole := m.Text("item", "name", "n")
	cases := map[string]string{
		"English sentence":     "no marks at all",
		"cut off":              whole[:len(whole)-1],
		"unknown id":           "\x02no.such.id\x03",
		"stray close":          "a\x03b",
		"stray open":           "a\x02b",
		"separator out of use": "a\x1fb\x1dc",
		"empty":                "",
	}
	for name, in := range cases {
		out := c.Decode(in, nil)
		if strings.ContainsAny(out, "\x02\x03\x1f\x1d") && name != "unknown id" {
			t.Errorf("%s: marks left in %q", name, out)
		}
	}
	if got := c.Decode("no marks at all", nil); got != "no marks at all" {
		t.Errorf("plain text changed to %q", got)
	}
	if got := c.Decode("\x02no.such.id\x03", nil); !strings.HasPrefix(got, MissingPrefix) {
		t.Errorf("unknown id = %q", got)
	}
}

// TestMarkedValuesStayClean: a value from a file is cleaned like in plain
// text, only the marks survive.
func TestMarkedValuesStayClean(t *testing.T) {
	t.Parallel()
	c := marksCatalog(t)
	got := c.Decode(c.Marked().Text("item", "name", "a\x1b[31mb\u202ec"), nil)
	if got != "a?[31mb?c is missing" {
		t.Errorf("got %q", got)
	}
}

func FuzzDecode(f *testing.F) {
	c := MustParse([]byte(marksYAML), nil)
	m := c.Marked()
	f.Add(m.Text("outer", "items", m.Text("item", "name", "a")))
	f.Add("\x02\x02\x03")
	f.Add("\x02item\x1fname\x1d\x02item\x03")
	f.Add("\x03\x1f\x1d\x02")
	f.Fuzz(func(t *testing.T, in string) {
		out := c.Decode(in, func(id string) (string, bool) { return "{name} " + id, id == "item" })
		if !utf8.ValidString(out) && utf8.ValidString(in) {
			t.Errorf("valid input gave invalid output %q", out)
		}
		if strings.ContainsAny(out, "\x02\x03") {
			t.Errorf("marks left in %q", out)
		}
	})
}
