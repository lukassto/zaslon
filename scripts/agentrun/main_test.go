package main

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
)

func TestDispatchUsage(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	if code := dispatch(context.Background(), nil, strings.NewReader(""), &out, &errb); code != 2 || !strings.Contains(errb.String(), "usage") {
		t.Fatalf("%d %q", code, errb.String())
	}
	if code := dispatch(context.Background(), []string{"nope"}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Fatalf("%d", code)
	}
}

func TestHookBuiltinBaselineThroughDispatch(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	in := `{"tool_name":"Bash","tool_input":{"command":"rm -rf /"}}`
	args := []string{"hook", "--builtin", "baseline", "--spec", "../../eval/baselines/regex-denylist.yaml"}
	if code := dispatch(context.Background(), args, strings.NewReader(in), &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) {
		t.Fatalf("baseline did not deny: %q", out.String())
	}
}

func TestResolveClaude(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test compares POSIX paths, and agentrun is a unix tool")
	}
	t.Parallel()
	if got, err := resolveClaude("/x/claude", "", "/r"); err != nil || got != "/x/claude" {
		t.Fatal(got, err)
	}
	if got, _ := resolveClaude("eval/agent/fake-claude.sh", "", "/r"); got != "/r/eval/agent/fake-claude.sh" {
		t.Fatal(got)
	}
}
