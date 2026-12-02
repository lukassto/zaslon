package banner

import (
	"strings"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Layout.Height != 8 || len(cfg.Word.Glyphs) != 6 || cfg.Animation.StepWidth != 3 {
		t.Errorf("unexpected defaults: %+v", cfg.Layout)
	}
}

func TestInvalidConfigIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"empty tagline", func(c *Config) { c.Tagline = "" }, "tagline is empty"},
		{"bad hex", func(c *Config) { c.Colors.Hero = "purple" }, "colour hero"},
		{"bad stop", func(c *Config) { c.Colors.Gradient[1] = "#12" }, "colour gradient"},
		{"stop count", func(c *Config) { c.Colors.Gradient = c.Colors.Gradient[:2] }, "exactly 3 stops, got 2"},
		{"dim range", func(c *Config) { c.Colors.OutlineDim = 2 }, "outline_dim"},
		{"step", func(c *Config) { c.Animation.StepWidth = 0 }, "step_width"},
		{"scan delay", func(c *Config) { c.Animation.ScanDelayMS = -1 }, "scan_delay_ms must not"},
		{"settle delay", func(c *Config) { c.Animation.SettleDelayMS = -1 }, "settle_delay_ms must not"},
		{"layout", func(c *Config) { c.Layout.Height = 1 }, "height must be at least 2"},
		{"solid", func(c *Config) { c.Word.Solid = "ab" }, "word.solid"},
		{"glyph rows", func(c *Config) { c.Word.Glyphs[0].Rows = nil }, "glyph Z has 0 rows"},
		{"glyph width", func(c *Config) { c.Word.Glyphs[0].Rows[1] = "x" }, "glyph Z must have"},
		{"mark chars", func(c *Config) { c.Mark.Chars.Top = "" }, "one character each"},
		{"mark legend key", func(c *Config) { c.Mark.Legend["HH"] = "hero" }, "one character each"},
		{"mark colour", func(c *Config) { c.Mark.Legend["S"] = "pink" }, "legend colour for S"},
		{"mark moving", func(c *Config) { c.Mark.Moving = "Q" }, "mark.moving"},
		{"mark unknown pixel", func(c *Config) { c.Mark.Rows[0] = "?HHHHHHH.SSS" }, "uses ?"},
		{"mark ragged", func(c *Config) { c.Mark.Rows[2] = "H" }, "equally wide"},
		{"mark empty", func(c *Config) { c.Mark.Rows = nil }, "non empty"},
		{"ansi", func(c *Config) { c.Ansi.Reset = "" }, "ansi sequence reset"},
		{"env", func(c *Config) { c.Env.Term = "" }, "env setting term"},
		{"env values", func(c *Config) { c.Env.TrueColorValues = nil }, "truecolor_values"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := DefaultConfig()
			if err != nil {
				t.Fatal(err)
			}
			tt.mutate(&cfg)
			_, err = New(cfg)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseConfigRejectsUnknownFieldsAndSyntax(t *testing.T) {
	if _, err := ParseConfig([]byte("tagline: x\nbogus: 1\n")); err == nil {
		t.Error("an unknown field must be an error")
	}
	if _, err := ParseConfig([]byte("tagline: [")); err == nil {
		t.Error("broken YAML must be an error")
	}
	if _, err := ParseConfig(nil); err == nil {
		t.Error("an empty document must fail validation")
	}
}

func TestMovingLeafOutsideTheGridIsClipped(t *testing.T) {
	cfg, _ := DefaultConfig()
	cfg.Mark.Shift = -5
	b, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if out := b.Static(None, "dev"); out == "" {
		t.Error("clipping must not break drawing")
	}
}

func TestCustomEnvironmentNames(t *testing.T) {
	cfg, _ := DefaultConfig()
	cfg.Env.ColorTerm = "MY_COLOR"
	b, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	get := func(k string) string { return map[string]string{"MY_COLOR": "24bit"}[k] }
	if got := b.DetectMode(get, true); got != TrueColor {
		t.Errorf("mode = %v, want truecolor", got)
	}
}

func BenchmarkColdLoad(b *testing.B) {
	for range b.N {
		if _, err := defaults(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkStatic(b *testing.B) {
	bn, _ := defaultBanner(b)
	for range b.N {
		_ = bn.Static(TrueColor, "dev")
	}
}
