package presence

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"
)

// Action is what the person is asked to approve.
type Action struct {
	// Command is the command name, for the audit log.
	Command string
	// Text says what happens, in words the person can judge, for example
	// "release ~/work for 4h". It is shown by the system prompts.
	Text string
	// Terminal is true when the person has just answered a question on the
	// controlling terminal. Only the terminal provider reads it.
	Terminal bool
}

// Result is how one provider ended.
type Result int

// The results. Unavailable falls through to the next provider. Denied and
// Granted end the check: a person who said no is not asked a second time by
// another provider.
const (
	Unavailable Result = iota
	Granted
	Denied
)

// Provider asks for one kind of proof.
type Provider interface {
	// Check returns the result and a short reason code for the audit log and
	// the messages. It never returns Granted unless the proof was given.
	Check(ctx context.Context, a Action) (Result, string)
}

// Prober is implemented by a provider that can tell, without asking the
// person anything, whether it can show its prompt on this machine.
type Prober interface {
	Available(ctx context.Context) bool
}

// Proof says who proved it.
type Proof struct {
	Provider string
	Strength Strength
}

// Errors of a check.
var (
	// ErrNoProvider means that no provider of the required strength could
	// answer, which is a refusal.
	ErrNoProvider = errors.New("no presence provider is available")
	// ErrDenied means that the person said no, or did not answer in time.
	ErrDenied = errors.New("presence was denied")
)

// Link is a provider with its place in the order.
type Link struct {
	Name     string
	Strength Strength
	P        Provider
}

// Chain tries its links in order.
type Chain struct {
	Links []Link
}

// Build keeps the entries of the configuration that run on goos and have an
// implementation. An entry without one is dropped, which leaves fewer ways to
// pass and never more.
func Build(cfg Config, goos string, impl map[string]Provider) Chain {
	var c Chain
	for _, e := range cfg.Providers {
		p, ok := impl[e.Name]
		if !ok || len(e.GOOS) > 0 && !slices.Contains(e.GOOS, goos) {
			continue
		}
		c.Links = append(c.Links, Link{Name: e.Name, Strength: e.Strength, P: p})
	}
	return c
}

// Resolve turns Auto into Strong when a strong provider reports itself
// available, and into Weak otherwise. A provider that cannot probe counts as
// available: the strict side. Any other strength is returned as it is.
func (c Chain) Resolve(ctx context.Context, floor Strength) Strength {
	if floor != Auto {
		return floor
	}
	for _, l := range c.Links {
		if l.Strength != Strong {
			continue
		}
		if p, ok := l.P.(Prober); !ok || p.Available(ctx) {
			return Strong
		}
	}
	return Weak
}

// CheckAuto is Check for a terminal command with the strength Auto. Where a
// strong provider exists it asks for a strong proof, so a script that types the
// yes on a pseudo terminal gets nowhere. The one way back to the plain yes is a
// strong provider that reports "no_agent": it is installed but nobody can
// answer (polkit without an authentication agent), which is the same as having
// none. A provider that failed any other way, and a person who said no, keep
// the refusal.
func (c Chain) CheckAuto(ctx context.Context, a Action, floor Strength) (Proof, []string, error) {
	resolved := c.Resolve(ctx, floor)
	proof, tried, err := c.Check(ctx, a, resolved)
	if floor == Auto && resolved == Strong && errors.Is(err, ErrNoProvider) && c.onlyNoAgent(tried) {
		return c.Check(ctx, a, Weak)
	}
	return proof, tried, err
}

// onlyNoAgent says that every strong provider answered "no_agent".
func (c Chain) onlyNoAgent(tried []string) bool {
	strong := 0
	for _, t := range tried {
		if strings.HasSuffix(t, ":too_weak") {
			continue
		}
		if !strings.HasSuffix(t, ":no_agent") {
			return false
		}
		strong++
	}
	return strong > 0
}

// Check asks the providers that are at least floor strong. It returns the proof
// of the first that grants, ErrDenied when one says no, and ErrNoProvider when
// none could answer. The second value lists what each provider answered, for
// the message and the audit entry.
func (c Chain) Check(ctx context.Context, a Action, floor Strength) (Proof, []string, error) {
	var tried []string
	for _, l := range c.Links {
		if l.Strength.Rank() < floor.Rank() {
			tried = append(tried, l.Name+":too_weak")
			continue
		}
		res, why := l.P.Check(ctx, a)
		tried = append(tried, l.Name+":"+why)
		switch res {
		case Granted:
			return Proof{Provider: l.Name, Strength: l.Strength}, tried, nil
		case Denied:
			return Proof{}, tried, ErrDenied
		case Unavailable:
			// The next provider may still answer.
		}
	}
	return Proof{}, tried, ErrNoProvider
}

// ReasonText builds the text of a system prompt: the prefix and the action text
// without control characters, cut at the configured length. The text is
// typed by a program, so it never carries what could pass as part of the
// system's own wording.
func (c Config) ReasonText(a Action) string {
	text := a.Text
	if text == "" {
		text = a.Command
	}
	var b strings.Builder
	space := false
	for _, r := range text {
		switch {
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r):
			space = b.Len() > 0
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(r)
		}
	}
	out := []rune(c.Reason.Prefix + b.String())
	if len(out) > c.Reason.MaxLength {
		out = append(out[:c.Reason.MaxLength-1], '…')
	}
	return string(out)
}
