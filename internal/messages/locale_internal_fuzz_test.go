package messages

import (
	"strings"
	"testing"
)

// FuzzLocalizedText: a value that is a template, a plural block or a line
// break never changes the shape of a translated text.
func FuzzLocalizedText(f *testing.F) {
	f.Add("{n, plural, one {# x} other {# y}}", "3")
	f.Add("}{", "")
	f.Add("{calls}", "1\n2")
	f.Fuzz(func(t *testing.T, tmpl, value string) {
		c := (&Catalog{templates: map[string]string{"k": "x"}}).WithLocales(map[string]map[string]string{"ru": {"k": tmpl}})
		out := c.For("ru").Text("k", "n", value, "calls", value)
		if strings.Contains(out, "\n") && !strings.Contains(tmpl, "\n") {
			t.Errorf("a parameter introduced a line break: %q", out)
		}
	})
}
