package main

import (
	"os"
	"testing"

	"github.com/lukassto/zaslon/internal/presence"
)

// TestMain replaces the system providers of every in-process run with a fake
// that approves, so no test shows a Touch ID or password sheet. The tests that
// start the built binary never reach a provider: they have no terminal and
// stdin is not the null device, and the one that does use the null device runs
// in process, see runNullStdin.
func TestMain(m *testing.M) {
	presenceChain = func(presence.Config) presence.Chain {
		return presence.Chain{Links: []presence.Link{
			{Name: presence.LocalAuth, Strength: presence.Strong, P: presence.Fake{Result: presence.Granted}},
			{Name: presence.Terminal, Strength: presence.Weak, P: presence.NewTerminal()},
		}}
	}
	os.Exit(m.Run())
}
