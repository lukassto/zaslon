//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// The console has no /dev/tty. CONIN$ and CONOUT$ always name the console of
// the process, even when stdin and stdout are redirected, which is the point:
// the answer must come from a person at the console, not from a pipe.
const (
	consoleIn  = "CONIN$"
	consoleOut = "CONOUT$"
	// enableEchoInput is ENABLE_ECHO_INPUT of the console input mode.
	enableEchoInput = 0x0004
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode = kernel32.NewProc("GetConsoleMode")
	setConsoleMode = kernel32.NewProc("SetConsoleMode")
)

func openPlatformTerminal() (*terminal, error) {
	in, err := os.OpenFile(consoleIn, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.Join(errors.New("no console available"), err)
	}
	out, err := os.OpenFile(consoleOut, os.O_WRONLY, 0)
	if err != nil {
		_ = in.Close()
		return nil, errors.Join(errors.New("no console available"), err)
	}
	return &terminal{in: in, out: out, echo: consoleEcho{h: syscall.Handle(in.Fd())}, closeAll: closeFiles(in, out)}, nil
}

// consoleEcho switches ENABLE_ECHO_INPUT of the console input handle.
type consoleEcho struct{ h syscall.Handle }

func (c consoleEcho) Off() (func(), error) {
	var mode uint32
	if r, _, err := getConsoleMode.Call(uintptr(c.h), uintptr(unsafe.Pointer(&mode))); r == 0 { //nolint:gosec // G103: the console API takes a pointer to the mode
		return nil, fmt.Errorf("read console mode: %w", err)
	}
	if r, _, err := setConsoleMode.Call(uintptr(c.h), uintptr(mode&^enableEchoInput)); r == 0 {
		return nil, fmt.Errorf("switch console echo off: %w", err)
	}
	return func() { _, _, _ = setConsoleMode.Call(uintptr(c.h), uintptr(mode)) }, nil
}
