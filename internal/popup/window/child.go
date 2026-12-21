package window

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/lukassto/zaslon/internal/popup/proc"
)

const maxStderrBytes = 8192

// Child is a started window script. The hook reads the first two stdout lines (started, then the answer) and nothing else.
type Child interface {
	// FirstLine returns the next line of stdout ("" at its end); timedOut is true when none came in time.
	FirstLine(timeout time.Duration) (line string, timedOut bool)
	// Finish waits for the exit and returns its code; ended is false (after a kill) when it does not end.
	Finish(timeout time.Duration) (code int, ended bool)
	// Kill ends the script and everything it started.
	Kill()
	// StderrText returns what the script wrote to stderr, at most 8 KiB.
	StderrText() string
}

// Spawner starts the script with the given arguments (program first).
type Spawner func(args []string) (Child, error)

type osChild struct {
	cmd   *exec.Cmd
	err   *os.File
	first chan string
}

// Spawn is the real [Spawner]: its own session, so the window outlives the
// hook, stdin from the null device and stderr in an unnamed temporary file, so
// nothing can ever get a broken pipe on stderr. Stdout is a pipe read for the
// first line only; the reminder state never prints again, so closing the read
// end cannot kill the script.
func Spawn(args []string) (Child, error) {
	errFile, err := os.CreateTemp("", "zaslon-popup-*")
	if err != nil {
		return nil, err //nolint:wrapcheck // only the failure is reported
	}
	_ = os.Remove(errFile.Name())
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec,noctx // detached on purpose, outlives the hook, the program is the fixed osascript path
	proc.Detach(cmd)
	cmd.Stderr = errFile
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_ = errFile.Close()
		return nil, err //nolint:wrapcheck // only the failure is reported
	}
	c := &osChild{cmd: cmd, err: errFile, first: make(chan string, 2)}
	go func() {
		// At most two lines matter: the started marker, then the answer.
		r := bufio.NewReader(out)
		for range 2 {
			line, err := r.ReadString('\n')
			c.first <- line
			if err != nil {
				return
			}
		}
	}()
	return c, nil
}

func (c *osChild) FirstLine(timeout time.Duration) (string, bool) {
	select {
	case line := <-c.first:
		if n := len(line); n > 0 && line[n-1] == '\n' {
			line = line[:n-1]
		}
		return line, false
	case <-time.After(timeout):
		return "", true
	}
}

func (c *osChild) Finish(timeout time.Duration) (int, bool) {
	done := make(chan struct{})
	go func() { _ = c.cmd.Wait(); close(done) }()
	select {
	case <-done:
		return c.cmd.ProcessState.ExitCode(), true
	case <-time.After(timeout):
		c.Kill()
		return 0, false
	}
}

func (c *osChild) Kill() {
	proc.KillGroup(c.cmd)
}

func (c *osChild) StderrText() string {
	if _, err := c.err.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	buf := make([]byte, maxStderrBytes)
	n, _ := io.ReadFull(c.err, buf)
	return string(buf[:n])
}
