package taint

import "github.com/lukassto/zaslon/internal/taint/system"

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

// Open prepares dir as a state directory with the embedded defaults and the
// real machine behind it. Use [New] to inject a configuration or fakes.
func Open(dir string) (*Store, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	return New(dir, cfg, SystemDeps(cfg))
}
