//go:build unix

package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tell.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test script must be executable
		t.Fatal(err)
	}
	return p
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestDetachStartsWithoutWaitingAndFeedsStdin(t *testing.T) {
	out := filepath.Join(t.TempDir(), "got")
	t.Setenv("ZASLON_TEST_OUT", out)
	// The command is slow and writes only at the end: Start must not wait for it.
	cmd := script(t, `sleep 0.3; cat > "$ZASLON_TEST_OUT"`)
	begun := time.Now()
	if err := (detachRunner{}).Start(context.Background(), cmd, []byte(`{"event":"redaction"}`), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(begun); took > 250*time.Millisecond {
		t.Errorf("Start waited %v for the command", took)
	}
	waitFor(t, "the command to write its input", func() bool {
		b, err := os.ReadFile(out) //nolint:gosec // temp file of the test
		return err == nil && string(b) == `{"event":"redaction"}`
	})
}

func TestDetachGivesTheCommandASessionOfItsOwn(t *testing.T) {
	out := filepath.Join(t.TempDir(), "got")
	t.Setenv("ZASLON_TEST_OUT", out)
	// It writes to both streams, which go nowhere, then reports its own id and
	// the id of its process group. A new session makes it the leader of both.
	cmd := script(t, `echo to-stdout; echo to-stderr >&2; cat > /dev/null; echo "$$ $(ps -o pgid= -p $$)" > "$ZASLON_TEST_OUT"`)
	if err := (detachRunner{}).Start(context.Background(), cmd, []byte("{}"), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	var ids []string
	waitFor(t, "the command to report", func() bool {
		b, err := os.ReadFile(out) //nolint:gosec // temp file of the test
		ids = strings.Fields(string(b))
		return err == nil && len(ids) == 2
	})
	if ids[0] != ids[1] {
		t.Errorf("process %s is in group %s, not the leader of its own", ids[0], ids[1])
	}
	if mine := strconv.Itoa(syscall.Getpgrp()); ids[1] == mine {
		t.Errorf("the command shares the process group %s of the hook", mine)
	}
}

func TestDetachEndsACommandAfterTheTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("ZASLON_TEST_OUT", pidFile)
	// exec keeps the pid: the timer kills the process that the shell became.
	cmd := script(t, `echo $$ > "$ZASLON_TEST_OUT"; exec sleep 30`)
	if err := (detachRunner{}).Start(context.Background(), cmd, []byte("{}"), 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var pid int
	waitFor(t, "the pid", func() bool {
		b, err := os.ReadFile(pidFile) //nolint:gosec // temp file of the test
		if err != nil {
			return false
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		pid = n
		return err == nil && n > 0
	})
	waitFor(t, "the command to be ended", func() bool { return syscall.Kill(pid, 0) != nil })
}

func TestDetachErrors(t *testing.T) {
	ctx := context.Background()
	if err := (detachRunner{}).Start(ctx, filepath.Join(t.TempDir(), "missing"), []byte("{}"), time.Second); err == nil {
		t.Error("a missing program started")
	}
	if err := (detachRunner{}).Start(ctx, script(t, "cat > /dev/null"), make([]byte, maxDetachStdin+1), time.Second); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("an oversize document: %v", err)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if err := (detachRunner{}).Start(done, script(t, "cat > /dev/null"), []byte("{}"), time.Second); err == nil {
		t.Error("a cancelled context started a process")
	}
	// A command that never reads its input must not block Start: the document
	// fits the pipe.
	begun := time.Now()
	if err := (detachRunner{}).Start(ctx, script(t, "sleep 1"), make([]byte, maxDetachStdin), 2*time.Second); err != nil {
		t.Errorf("a command that does not read: %v", err)
	}
	if time.Since(begun) > 500*time.Millisecond {
		t.Errorf("Start blocked for %v", time.Since(begun))
	}
}
