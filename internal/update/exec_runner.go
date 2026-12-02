package update

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
)

// ExecRunner runs real programs. It is Runner and PathFinder in one.
type ExecRunner struct {
	// MaxOutput bounds the combined output kept in memory.
	MaxOutput int64
}

// Run starts path with args, without a shell, with the context as the timeout.
func (r ExecRunner) Run(ctx context.Context, path string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // The path comes from LookPath or the validated install target, args from config.
	out := &cappedBuffer{capacity: r.MaxOutput}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		return out.buf.Bytes(), fmt.Errorf("run %s: %w", path, err)
	}
	return out.buf.Bytes(), nil
}

// LookPath resolves name on PATH.
func (ExecRunner) LookPath(name string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("look up %s: %w", name, err)
	}
	return p, nil
}

// cappedBuffer keeps the first capacity bytes and drops the rest, so a program that
// prints without end cannot fill the memory. It always reports a full write,
// otherwise the program would get a broken pipe instead of finishing.
type cappedBuffer struct {
	buf      bytes.Buffer
	capacity int64
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.capacity - int64(c.buf.Len()); room > 0 {
		c.buf.Write(p[:min(int64(len(p)), room)])
	}
	return len(p), nil
}
