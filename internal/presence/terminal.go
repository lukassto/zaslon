package presence

import "context"

// terminalProvider is satisfied by a yes on the controlling terminal that the
// CLI asked a moment ago. It checks nothing itself: the CLI opens /dev/tty,
// which a process without a controlling terminal cannot do, and sets
// Action.Terminal after the yes. It is weak, because a script can open a
// pseudo terminal of its own and type the yes.
type terminalProvider struct{}

// NewTerminal returns the terminal provider.
func NewTerminal() Provider { return terminalProvider{} }

func (terminalProvider) Check(_ context.Context, a Action) (Result, string) {
	if a.Terminal {
		return Granted, "ok"
	}
	return Unavailable, "no_terminal"
}
