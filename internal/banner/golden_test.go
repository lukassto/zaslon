package banner

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"
)

var modes = map[string]Mode{"none": None, "ansi256": ANSI256, "truecolor": TrueColor}

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The goldens were produced by the hard coded implementation before the
// logo became data, so these tests pin that the refactor changed no byte.
func TestStaticMatchesGolden(t *testing.T) {
	for name, m := range modes {
		t.Run(name, func(t *testing.T) {
			if got := Static(m, "dev"); got != golden(t, "static_"+name+".golden") {
				t.Errorf("static banner differs from golden for mode %s", name)
			}
			long := "v1.2.3-rc1 (abcdef0, 2026-12-01)"
			if got := Static(m, long); got != golden(t, "static_long_"+name+".golden") {
				t.Errorf("long version banner differs from golden for mode %s", name)
			}
		})
	}
}

func TestAnimateMatchesGolden(t *testing.T) {
	for name, m := range modes {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			var delays []time.Duration
			Animate(&buf, m, "dev", func(d time.Duration) { delays = append(delays, d) })
			got := buf.String() + fmt.Sprintf("\n--delays %v\n", delays)
			if got != golden(t, "animate_"+name+".golden") {
				t.Errorf("animation differs from golden for mode %s", name)
			}
		})
	}
}
