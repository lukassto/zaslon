package steps

import (
	"bytes"
	_ "embed" // defaults.yml is part of the binary.
	"errors"
	"fmt"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed defaults.yml
var defaultsYAML []byte

// Config is the look of a step list.
type Config struct {
	Indent     string `yaml:"indent"`
	LabelWidth int    `yaml:"label_width"`
	Gap        string `yaml:"gap"`
	RowGap     string `yaml:"row_gap"`
	Mark       Mark   `yaml:"mark"`
	Bar        Bar    `yaml:"bar"`
	Glyphs     Glyphs `yaml:"glyphs"`
	PlainMarks Marks  `yaml:"plain_marks"`
	Animation  Anim   `yaml:"animation"`
	Style      Style  `yaml:"style"`
}

// Mark is the block Z mark: three lines and the gap before the text beside it.
type Mark struct {
	Top    string `yaml:"top"`
	Mid    string `yaml:"mid"`
	Bottom string `yaml:"bottom"`
	Gap    string `yaml:"gap"`
}

// Bar is the progress bar.
type Bar struct {
	Width  int    `yaml:"width"`
	Filled string `yaml:"filled"`
	Empty  string `yaml:"empty"`
}

// Glyphs are the symbols in front of a step line on a colour terminal.
type Glyphs struct {
	Pending string `yaml:"pending"`
	Skipped string `yaml:"skipped"`
	OK      string `yaml:"ok"`
	Warn    string `yaml:"warn"`
	Fail    string `yaml:"fail"`
}

// Marks are the status words of a step line without a colour terminal.
type Marks struct {
	OK   string `yaml:"ok"`
	Warn string `yaml:"warn"`
	Fail string `yaml:"fail"`
}

// Anim holds the frames and timings of the live step lines.
type Anim struct {
	Spinner     []string      `yaml:"spinner"`
	Finish      []string      `yaml:"finish"`
	Tick        time.Duration `yaml:"tick"`
	FinishFrame time.Duration `yaml:"finish_frame"`
}

// Style holds the escape sequences. CursorUp has an {n} placeholder.
type Style struct {
	OK         string `yaml:"ok"`
	Warn       string `yaml:"warn"`
	Fail       string `yaml:"fail"`
	Dim        string `yaml:"dim"`
	Bold       string `yaml:"bold"`
	HideCursor string `yaml:"hide_cursor"`
	ShowCursor string `yaml:"show_cursor"`
	Reset      string `yaml:"reset"`
	CursorUp   string `yaml:"cursor_up"`
	ClearLine  string `yaml:"clear_line"`
}

// Transition is how long a finished step shows its finish frames.
func (a Anim) Transition() time.Duration { return time.Duration(len(a.Finish)) * a.FinishFrame }

// DefaultConfig returns the embedded look.
func DefaultConfig() (Config, error) { return Parse(defaultsYAML) }

// Parse decodes and validates a look. Unknown keys are an error.
func Parse(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("steps config: %w", err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("steps config: %w", err)
	}
	return c, nil
}

// Validate checks that the look is complete.
func (c Config) Validate() error {
	return errors.Join(c.validateShapes(), c.validateSymbols(), c.validateAnimation(), c.validateStyle())
}

func (c Config) validateShapes() error {
	var errs []error
	if c.LabelWidth <= 0 || c.Bar.Width <= 0 {
		errs = append(errs, errors.New("label_width and bar.width must be positive"))
	}
	if m := c.Mark; m.Top == "" || m.Mid == "" || m.Bottom == "" {
		errs = append(errs, errors.New("mark needs top, mid and bottom"))
	}
	if c.Bar.Filled == "" || c.Bar.Empty == "" {
		errs = append(errs, errors.New("bar needs filled and empty"))
	}
	return errors.Join(errs...)
}

func (c Config) validateSymbols() error {
	var errs []error
	if g := c.Glyphs; g.Pending == "" || g.Skipped == "" || g.OK == "" || g.Warn == "" || g.Fail == "" {
		errs = append(errs, errors.New("glyphs needs all five symbols"))
	}
	if m := c.PlainMarks; m.OK == "" || m.Warn == "" || m.Fail == "" {
		errs = append(errs, errors.New("plain_marks needs all three marks"))
	}
	return errors.Join(errs...)
}

func (c Config) validateAnimation() error {
	if a := c.Animation; len(a.Spinner) == 0 || a.Tick <= 0 || a.FinishFrame <= 0 {
		return errors.New("animation needs a spinner, a positive tick and a positive finish_frame")
	}
	return nil
}

func (c Config) validateStyle() error {
	if s := c.Style; s.Reset == "" || s.ClearLine == "" || s.Bold == "" || s.HideCursor == "" || s.ShowCursor == "" ||
		!strings.Contains(s.CursorUp, "{n}") {
		return errors.New("style needs reset, bold, clear_line, hide_cursor, show_cursor and a cursor_up with {n}")
	}
	return nil
}
