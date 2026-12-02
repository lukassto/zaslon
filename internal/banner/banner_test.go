package banner

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func defaultBanner(tb testing.TB) (*Banner, Config) {
	tb.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		tb.Fatal(err)
	}
	b, err := New(cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return b, cfg
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDetectMode(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		tty  bool
		want Mode
	}{
		{"not a terminal", map[string]string{"COLORTERM": "truecolor"}, false, None},
		{"NO_COLOR wins", map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"}, true, None},
		{"dumb terminal", map[string]string{"TERM": "dumb"}, true, None},
		{"truecolor", map[string]string{"COLORTERM": "truecolor", "TERM": "xterm"}, true, TrueColor},
		{"24bit", map[string]string{"COLORTERM": "24bit"}, true, TrueColor},
		{"256 colours", map[string]string{"TERM": "xterm-256color"}, true, ANSI256},
		{"plain xterm", map[string]string{"TERM": "xterm"}, true, None},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DetectMode(env(tt.env), tt.tty); got != tt.want {
				t.Errorf("DetectMode = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStaticWithoutColourHasNoEscapes(t *testing.T) {
	_, cfg := defaultBanner(t)
	out := Static(None, "dev")
	if strings.Contains(out, "\x1b") {
		t.Fatalf("plain banner contains escape sequences: %q", out)
	}
	for _, want := range []string{"███████╗", "╚██████╔╝", cfg.Tagline, "dev"} {
		if !strings.Contains(out, want) {
			t.Errorf("banner is missing %q", want)
		}
	}
	if n := strings.Count(out, "\n"); n != cfg.Layout.Height {
		t.Errorf("banner has %d lines, want %d", n, cfg.Layout.Height)
	}
}

func TestStaticColours(t *testing.T) {
	if out := Static(TrueColor, "dev"); !strings.Contains(out, "\x1b[38;2;185;35;255m") {
		t.Error("truecolor banner lacks the Orchid UV hero colour")
	}
	if out := Static(TrueColor, "dev"); !strings.Contains(out, "\x1b[38;2;204;255;0m") {
		t.Error("truecolor banner lacks the acid signal colour for the version")
	}
	if out := Static(ANSI256, "dev"); !strings.Contains(out, "\x1b[38;5;") || strings.Contains(out, "38;2;") {
		t.Error("256 colour banner must use 38;5 sequences only")
	}
}

func TestAnimateEndsOnStaticBannerAndRestoresCursor(t *testing.T) {
	var buf bytes.Buffer
	frames := 0
	Animate(&buf, TrueColor, "dev", func(time.Duration) { frames++ })
	out := buf.String()
	if frames < 5 {
		t.Errorf("only %d frames", frames)
	}
	if !strings.HasPrefix(out, "\x1b[?25l") || !strings.HasSuffix(out, "\x1b[?25h") {
		t.Error("cursor must be hidden first and restored last")
	}
	if !strings.Contains(out, Static(TrueColor, "dev")) {
		t.Error("animation must end on the finished banner")
	}
}

func TestAnimateWithoutColourIsStatic(t *testing.T) {
	var buf bytes.Buffer
	Animate(&buf, None, "dev", func(time.Duration) { t.Fatal("must not sleep without colour") })
	if buf.String() != Static(None, "dev") {
		t.Error("expected exactly the static banner")
	}
}

func TestGateOpens(t *testing.T) {
	b, _ := defaultBanner(t)
	closed := b.th.render(b.th.layout("dev", 0), None, 999)
	open := b.th.render(b.th.layout("dev", 1), None, 999)
	if closed == open {
		t.Fatal("the closed and the ajar mark must differ")
	}
	if !strings.HasPrefix(open, "███████") {
		t.Errorf("ajar mark: the top leaf must reach column 0, got %q", strings.SplitN(open, "\n", 2)[0])
	}
	if !strings.HasPrefix(closed, " ███████") {
		t.Errorf("closed mark: the top leaf must start at column 1, got %q", strings.SplitN(closed, "\n", 2)[0])
	}
}
