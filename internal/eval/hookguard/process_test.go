package hookguard

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

func now() time.Time { return time.Now() }

func TestExecProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	p := ExecProcess(now)
	ctx := context.Background()
	res, err := p(ctx, Spec{Path: "/bin/sh", Args: []string{"-c", "cat; echo err >&2; exit 2"}, Env: []string{}, Stdin: []byte("in"), Cap: 100})
	if err != nil || res.Exit != 2 || string(res.Stdout) != "in" || strings.TrimSpace(string(res.Stderr)) != "err" || res.Wall <= 0 {
		t.Fatalf("%+v %v", res, err)
	}
	res, err = p(ctx, Spec{Path: "/bin/sh", Args: []string{"-c", "echo 0123456789"}, Cap: 4})
	if err != nil || !res.Truncated || string(res.Stdout) != "0123" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err = p(ctx, Spec{Path: "/nonexistent/guard"}); err == nil {
		t.Fatal("missing binary must be an error")
	}
	cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err = p(cctx, Spec{Path: "/bin/sh", Args: []string{"-c", "sleep 5"}}); err == nil {
		t.Fatal("timeout must be an error")
	}
}
