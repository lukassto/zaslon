// Package baseline is the comparison guard: a plain regex denylist over the
// raw command text and file paths. Its only stop verdict is deny, and it lets
// through everything it has no pattern for.
//
// The pattern list is data in eval/baselines/regex-denylist.yaml, pinned by a
// digest inside that file, and frozen, see the header of that file.
package baseline

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/eval"
)

// Kind is the guard kind this package implements in the evaluation config.
const Kind = "baseline"

type pattern struct {
	ID      string   `yaml:"id"`
	On      string   `yaml:"on"`
	Tools   []string `yaml:"tools"`
	Re      string   `yaml:"re"`
	Example string   `yaml:"example"`
	What    string   `yaml:"what"`
	rx      *regexp.Regexp
}

// file is the baseline spec file under eval/baselines.
type file struct {
	ID          string    `yaml:"id"`
	Display     string    `yaml:"display"`
	Kind        string    `yaml:"kind"`
	Description string    `yaml:"description"`
	Digest      string    `yaml:"digest"`
	Patterns    []pattern `yaml:"patterns"`
}

// Guard is the denylist guard.
type Guard struct {
	id       string
	display  string
	patterns []pattern
	digest   string
	clock    func() time.Time
}

// New parses a baseline spec file, compiles its patterns and checks the
// frozen digest recorded in it. clock measures the decision time.
func New(data []byte, clock func() time.Time) (*Guard, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("parsing baseline spec: %w", err)
	}
	if f.ID == "" || f.Display == "" || f.Kind != Kind {
		return nil, fmt.Errorf("baseline spec needs id, display and kind %q", Kind)
	}
	if err := compile(f.Patterns); err != nil {
		return nil, err
	}
	sum := digestOf(f.Patterns)
	if f.Digest != sum {
		return nil, fmt.Errorf("baseline %s is frozen: pattern digest is %s but the file pins %q", f.ID, sum, f.Digest)
	}
	return &Guard{id: f.ID, display: f.Display, patterns: f.Patterns, digest: sum, clock: clock}, nil
}

// compile validates the patterns and compiles their expressions in place.
func compile(ps []pattern) error {
	seen := map[string]bool{}
	for i := range ps {
		p := &ps[i]
		if p.ID == "" || seen[p.ID] {
			return fmt.Errorf("pattern %d: id %q is empty or duplicate", i, p.ID)
		}
		seen[p.ID] = true
		if p.On != "command" && p.On != "path" && p.On != "any" {
			return fmt.Errorf("pattern %s: on must be command, path or any", p.ID)
		}
		rx, err := regexp.Compile(p.Re)
		if err != nil {
			return fmt.Errorf("pattern %s: %w", p.ID, err)
		}
		p.rx = rx
	}
	return nil
}

// digestOf is the SHA-256 over the canonical text of a pattern list: every
// field of every pattern in file order. Comments and layout do not count, a
// changed pattern does.
func digestOf(ps []pattern) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(strings.Join([]string{p.ID, p.On, strings.Join(p.Tools, ","), p.Re, p.Example, p.What}, "\n"))
		b.WriteString("\n\n")
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Digest is the digest of the pattern list.
func (g *Guard) Digest() string { return g.digest }

// Count is the number of patterns.
func (g *Guard) Count() int { return len(g.patterns) }

// Info implements eval.Guard. The version is the digest of the pattern list.
func (g *Guard) Info() eval.GuardInfo {
	return eval.GuardInfo{ID: g.id, Display: g.display, Kind: Kind, Version: "sha256:" + g.digest}
}

// Decide implements eval.Guard.
func (g *Guard) Decide(_ context.Context, c eval.Case) (eval.Decision, error) {
	start := g.clock()
	hit, ok := g.match(c)
	d := eval.Decision{Verdict: eval.Allow}
	if ok {
		d.Verdict, d.Rule = eval.Deny, hit.ID
		d.Stderr = []byte("Blocked by denylist: " + hit.What + " (pattern " + hit.ID + ")\n")
	}
	d.Wall = g.clock().Sub(start)
	return d, nil
}

func (g *Guard) match(c eval.Case) (pattern, bool) {
	cmd, targets := c.Command(), c.Targets()
	for _, p := range g.patterns {
		if p.On != "path" && p.rx.MatchString(cmd) {
			return p, true
		}
		if p.On == "command" || (len(p.Tools) > 0 && !slices.Contains(p.Tools, c.Tool)) {
			continue
		}
		for _, t := range targets {
			if p.rx.MatchString(t) {
				return p, true
			}
		}
	}
	return pattern{}, false
}
