package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"time"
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

// detachRunner starts the notify command for a redaction. It lives in the
// composition root like execRunner: no package of the hook path starts a
// process, and the hook path has no network code, so the command is what
// reaches the person, however it does that.
type detachRunner struct {
	// afterFunc schedules the end of the command and returns what cancels it.
	// Nil means time.AfterFunc. Tests set it to end the command at a moment
	// they choose, not after a wall clock time a loaded machine may overrun.
	afterFunc func(d time.Duration, f func()) (stop func() bool)
}

// maxDetachStdin bounds the document written to the command, which has to fit
// the pipe at once because nothing reads from it while Start writes.
const maxDetachStdin = 16 << 10

// Start runs name in a session of its own, so the end of the hook process or of
// the terminal does not end it, writes stdin and returns without waiting. The
// output goes nowhere: a child that kept the pipes of the hook would make the
// host wait for it. A timer ends the command, with the processes of its group,
// after timeout while this process lives, which for a hook is not long, and the
// session keeps it from the signals of the host.
func (r detachRunner) Start(ctx context.Context, name string, stdin []byte, timeout time.Duration) error {
	if len(stdin) > maxDetachStdin {
		return fmt.Errorf("%s: input larger than %d bytes", name, maxDetachStdin)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	cmd := exec.Command(name) //nolint:gosec // G204: the program is the notify command the user configured, started without a shell
	in, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	stop := r.schedule(timeout, func() { endDetached(cmd.Process) })
	go func() {
		_ = cmd.Wait()
		stop()
	}()
	_, werr := in.Write(stdin)
	cerr := in.Close()
	if werr != nil {
		return fmt.Errorf("%s: %w", name, werr)
	}
	if cerr != nil {
		return fmt.Errorf("%s: %w", name, cerr)
	}
	return nil
}

func (r detachRunner) schedule(d time.Duration, f func()) (stop func() bool) {
	if r.afterFunc != nil {
		return r.afterFunc(d, f)
	}
	return time.AfterFunc(d, f).Stop
}
