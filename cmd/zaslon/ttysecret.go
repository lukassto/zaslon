package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// echoControl switches the echo of a terminal. The implementation is the one
// platform specific part of a secret prompt: stty on Unix, the console mode
// on Windows. Tests use a fake.
type echoControl interface {
	// Off turns the echo off and returns the function that restores the
	// previous state.
	Off() (restore func(), err error)
}

// terminal is an opened controlling terminal: the file to read answers from,
// the one to show prompts on, and its echo control. On Unix both files are the
// same /dev/tty, on Windows they are CONIN$ and CONOUT$.
type terminal struct {
	in   io.ReadCloser
	out  io.Writer
	echo echoControl
	// closeAll releases every handle the terminal opened.
	closeAll func()
}

// openTerminal opens the controlling terminal. It never falls back to stdin:
// whatever started the process controls that. Without a terminal it fails and
// the caller refuses to ask.
func openTerminal() (*terminal, error) {
	t, err := openPlatformTerminal()
	if err != nil {
		return nil, fmt.Errorf("open terminal: %w", err)
	}
	return t, nil
}

// openTTY opens the terminal for a yes or no question.
func openTTY() (io.ReadCloser, error) {
	t, err := openTerminal()
	if err != nil {
		return nil, err
	}
	return closer{Reader: t.in, close: t.closeAll}, nil
}

// closer closes every handle of a terminal when the reader is closed.
type closer struct {
	io.Reader
	close func()
}

func (c closer) Close() error {
	c.close()
	return nil
}

// readTTYSecret prompts on the controlling terminal and reads one line from
// it with echo off. It never reads stdin.
func readTTYSecret(prompt string) (string, error) {
	t, err := openTerminal()
	if err != nil {
		return "", err
	}
	defer t.closeAll()
	return readSecret(t, prompt)
}

// readSecret shows the prompt and reads one line with the echo off. The echo
// is restored on every path.
func readSecret(t *terminal, prompt string) (string, error) {
	restore, err := t.echo.Off()
	if err != nil {
		return "", err
	}
	defer restore()
	if _, err := io.WriteString(t.out, prompt); err != nil {
		return "", fmt.Errorf("write prompt: %w", err)
	}
	line, err := bufio.NewReader(t.in).ReadString('\n')
	_, _ = io.WriteString(t.out, "\n")
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read from terminal: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// closeFiles closes files in order and ignores the errors: a terminal handle
// has nothing left to flush.
func closeFiles(files ...*os.File) func() {
	return func() {
		for _, f := range files {
			_ = f.Close()
		}
	}
}
