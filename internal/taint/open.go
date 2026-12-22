package taint

import (
	"time"

	"github.com/lukassto/zaslon/internal/taint/system"
)

// SystemDeps wires the real clock, file system, locks and ownership check.
func SystemDeps(cfg Config) Deps {
	clock := system.Clock{}
	l := cfg.Locks
	return Deps{
		Clock: clock,
		FS:    system.FS{},
		Locker: system.Locker{
			Cfg:   system.LockConfig{Wait: l.Wait, BackoffStart: l.BackoffStart, BackoffMax: l.BackoffMax, StaleAfter: l.StaleAfter, Poll: l.Poll, Mode: cfg.Files.LockMode},
			Clock: clock,
		},
		Trust: system.Trust{},
	}
}

// Option changes the embedded defaults that [Open] starts from.
type Option func(*Config)

// WithDecay sets how long a session must stay quiet before its taint drops.
// Zero keeps a taint until a person clears it.
func WithDecay(after time.Duration) Option {
	return func(c *Config) { c.Decay.After = after }
}

// Open prepares dir as a state directory with the embedded defaults and the
// real machine behind it. Use [New] to inject a configuration or fakes.
func Open(dir string, opts ...Option) (*Store, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	for _, o := range opts {
		o(&cfg)
	}
	return New(dir, cfg, SystemDeps(cfg))
}
