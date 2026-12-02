package app

import (
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/lukassto/zaslon/internal/canary"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/slashpath"
)

// CanarySnapshot is one view of the decoy registry. [canary.Snapshot]
// satisfies it, tests pass fakes.
type CanarySnapshot interface {
	Check(path string) (canary.Canary, bool)
	Match(text string) []canary.Hit
	Canaries() []canary.Canary
}

// CanaryLoader reads the registry. A non-nil error comes with a usable
// snapshot that holds the records that were valid, see [canary.Store.Load].
type CanaryLoader func() (CanarySnapshot, error)

// StoreLoader adapts a store to a [CanaryLoader].
func StoreLoader(s *canary.Store) CanaryLoader {
	return func() (CanarySnapshot, error) {
		snap, err := s.Load()
		if snap == nil {
			return nil, err
		}
		return snap, err
	}
}

// Canary is the registry of one hook call. It loads the registry on first
// use and keeps that one snapshot, so the policy and the output scan of a
// call agree. It implements [policy.CanaryChecker].
type Canary struct {
	load CanaryLoader
	hash canary.HashConfig

	once sync.Once
	snap CanarySnapshot
	err  error
	byRf map[string]canary.Canary
}

var _ policy.CanaryChecker = (*Canary)(nil)

// NewCanary returns the registry of a call. hash shapes the references.
func NewCanary(load CanaryLoader, hash canary.HashConfig) *Canary {
	return &Canary{load: load, hash: hash}
}

// ready loads the snapshot once. A loader that returns no snapshot counts as
// an unreadable, empty registry.
func (c *Canary) ready() {
	c.once.Do(func() {
		c.snap, c.err = c.load()
		c.byRf = map[string]canary.Canary{}
		if c.snap == nil {
			return
		}
		for _, k := range c.snap.Canaries() {
			c.byRf[k.Ref(c.hash)] = k
		}
	})
}

// Err is the load error of the registry, nil when it was read in full.
func (c *Canary) Err() error {
	c.ready()
	return c.err
}

// Unreadable implements [policy.CanaryChecker].
func (c *Canary) Unreadable() bool { return c.Err() != nil }

// Check implements [policy.CanaryChecker].
func (c *Canary) Check(abs string) (string, bool) {
	c.ready()
	if c.snap == nil {
		return "", false
	}
	k, ok := c.snap.Check(hostPath(runtime.GOOS, abs))
	if !ok {
		return "", false
	}
	return k.Ref(c.hash), true
}

// Match implements [policy.CanaryChecker].
func (c *Canary) Match(text string) []policy.CanaryHit {
	hits := c.hits(text)
	out := make([]policy.CanaryHit, len(hits))
	for i, h := range hits {
		out[i] = policy.CanaryHit{Ref: h.Ref, Kind: h.Kind, Form: h.Form}
	}
	return out
}

func (c *Canary) hits(text string) []canary.Hit {
	c.ready()
	if c.snap == nil {
		return nil
	}
	return c.snap.Match(text)
}

// Lookup returns the canary behind a reference. The reference is the only
// thing the policy and the audit log carry, so this is how an audit entry
// gets the id and the path.
func (c *Canary) Lookup(ref string) (canary.Canary, bool) {
	c.ready()
	k, ok := c.byRf[ref]
	return k, ok
}

// describe renders refs for the audit log: reference, id and path of each
// decoy, never a value.
func (c *Canary) describe(refs []string) string {
	parts := make([]string, len(refs))
	for i, ref := range refs {
		parts[i] = ref
		if k, ok := c.Lookup(ref); ok {
			parts[i] = ref + " id=" + k.ID + " path=" + k.Path
		}
	}
	return strings.Join(parts, "; ")
}

// maxRedactLines bounds the per line pass of [Canary.redactString].
const maxRedactLines = 4096

// redactString replaces what holds a decoy value in s by a marker that names
// the decoy. It works line by line, so a long output keeps its other lines,
// and falls back to the whole string when a value is cut over several lines
// or the text has too many lines. refs lists every decoy that was found.
func (c *Canary) redactString(s string) (string, []string) {
	hits := c.hits(s)
	if len(hits) == 0 {
		return s, nil
	}
	refs := hitRefs(hits)
	lines := strings.Split(s, "\n")
	if len(lines) > 1 && len(lines) <= maxRedactLines {
		for i, l := range lines {
			if lh := c.hits(l); len(lh) > 0 {
				lines[i] = redactMarker(hitRefs(lh))
			}
		}
		if joined := strings.Join(lines, "\n"); len(c.hits(joined)) == 0 {
			return joined, refs
		}
	}
	return redactMarker(refs), refs
}

func hitRefs(hits []canary.Hit) []string {
	var refs []string
	for _, h := range hits {
		if !slices.Contains(refs, h.Ref) {
			refs = append(refs, h.Ref)
		}
	}
	return refs
}

// redactMarker is the text that stands in for a decoy value. It uses the
// same shape as the placeholders of the secret redaction.
func redactMarker(refs []string) string {
	return "[REDACTED:" + strings.Join(refs, ",") + "]"
}

// hostPath turns the slash form the policy works in ("/c/Users/me") into the
// path the registry stores. Only Windows needs the change: there the slash
// form is not absolute and the registry holds drive letter paths.
func hostPath(goos, p string) string {
	if goos == "windows" {
		return slashpath.Native(p)
	}
	return p
}
