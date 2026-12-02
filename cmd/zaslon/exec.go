package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
)

// execRunner starts the external programs of audit anchors: the key store
// tools and the user defined anchor command. It lives in the composition root
// so that no package of the hook path imports os/exec for it.
type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: running the key store tool and the user's own anchor command is the purpose
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out.Bytes(), nil
}
