package notify

import (
	"context"
	"encoding/json"
	"time"
)

// commandChannel runs a local program. It gets the kind and the rule id as
// arguments and the whole message as JSON on its standard input, never through
// a shell.
type commandChannel struct {
	path string
	run  Runner
}

func newCommand(spec ChannelSpec, d Deps) Channel {
	return commandChannel{path: spec.Command, run: d.Runner}
}

// Send runs the program. It cannot tell a delivered message from a failed one
// except by the exit status.
func (c commandChannel) Send(ctx context.Context, m Message) Result {
	if c.run == nil {
		return Failed(ErrTransient)
	}
	in, _ := json.Marshal(map[string]string{
		"kind": m.Kind, "title": m.Title, "detail": m.Detail, "rule": m.Rule, "project": m.Project,
		"time": m.When.Format(time.RFC3339), "text": m.Text(),
	})
	if _, err := c.run.Run(ctx, c.path, []string{m.Kind, m.Rule}, in); err != nil {
		return Failed(ErrTransient)
	}
	return Sent()
}
