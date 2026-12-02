// Package banner draws the Zaslon start screen for interactive terminals.
//
// It is only ever used for the human facing CLI. The hook path must never
// import or call it: hosts read stdout and stderr of a hook as data.
//
// Palette, tagline, wordmark, mark pixels, timings and escape sequences are
// data in data/banner.yaml. [New] validates a [Config] and returns a [Banner];
// the package level functions use the embedded defaults.
package banner

import (
	"io"
	"time"
)

// Banner draws one validated theme. It holds no mutable state.
type Banner struct{ th theme }

// New validates cfg and returns a Banner for it.
func New(cfg Config) (*Banner, error) {
	t, err := compile(cfg)
	if err != nil {
		return nil, err
	}
	return &Banner{th: t}, nil
}

// Static returns the finished banner.
func (b *Banner) Static(m Mode, version string) string {
	grid := b.th.layout(version, 1)
	return b.th.render(grid, m, len(grid[0])+1)
}

// Animate plays the start animation. Without colour it writes the static
// banner only. sleep is injected so tests run without waiting.
func (b *Banner) Animate(w io.Writer, m Mode, version string, sleep func(time.Duration)) {
	if m == None {
		_, _ = io.WriteString(w, b.Static(m, version))
		return
	}
	b.th.animate(w, m, version, sleep)
}

func defaults() (*Banner, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	return New(cfg)
}

// DetectMode picks the richest colour mode the terminal announces, using the
// embedded defaults. A broken build (invalid embedded data) yields no colour.
func DetectMode(getenv func(string) string, tty bool) Mode {
	b, err := defaults()
	if err != nil {
		return None
	}
	return b.DetectMode(getenv, tty)
}

// Static returns the finished banner for the embedded defaults. A broken
// build yields an empty string, a test keeps that from shipping.
func Static(m Mode, version string) string {
	b, err := defaults()
	if err != nil {
		return ""
	}
	return b.Static(m, version)
}

// Animate plays the start animation for the embedded defaults.
func Animate(w io.Writer, m Mode, version string, sleep func(time.Duration)) {
	if b, err := defaults(); err == nil {
		b.Animate(w, m, version, sleep)
	}
}
