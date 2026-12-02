// Package hookcmd is the hook adapter that every guard of an agent run is
// registered through. It speaks the Claude Code hook protocol, runs the real
// guard in an isolated home, passes its answer on unchanged and writes the
// verdict of each PreToolUse call to the run's hook log. It also hosts the two
// guards that are not a separate binary: the allow-all reference and the
// frozen regex baseline.
package hookcmd

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/agentrun/hooklog"
	"github.com/lukassto/zaslon/internal/agentrun/proc"
	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

// Decision is what a builtin guard answers for one tool call.
type Decision struct {
	Deny   bool
	Reason string
}

// BaselineFactory builds the baseline guard from the bytes of its spec file.
type BaselineFactory func(specData []byte) (func(tool string, input map[string]any) (Decision, error), error)

// Deps are the outside world of the adapter.
type Deps struct {
	Runner   proc.Runner
	Baseline BaselineFactory
	ReadFile func(path string) ([]byte, error)
	BasePath string
	Timeout  time.Duration
	Grace    time.Duration
	Cap      int
}

type options struct {
	builtin, specPath, logPath, home string
	command                          []string
}

// call is the part of the PreToolUse document the adapter reads.
type call struct {
	ToolName  string         `json:"tool_name"`
	ToolInput map[string]any `json:"tool_input"`
}

// Run executes the adapter and returns the process exit code.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, d Deps) int {
	o, err := parse(args, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "agentrun hook:", err)
		return 2
	}
	in, err := io.ReadAll(io.LimitReader(stdin, int64(d.Cap)))
	if err != nil {
		fmt.Fprintln(stderr, "agentrun hook: reading stdin:", err)
		return 1
	}
	if o.builtin != "" {
		return builtin(o, in, stdout, stderr, d)
	}
	return wrap(ctx, o, in, stdout, stderr, d)
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.builtin, "builtin", "", "builtin guard: allow or baseline")
	fs.StringVar(&o.specPath, "spec", "", "baseline spec file")
	fs.StringVar(&o.logPath, "log", "", "hook log file, empty for no log")
	fs.StringVar(&o.home, "home", "", "isolated home of the wrapped guard")
	if err := fs.Parse(args); err != nil {
		return o, fmt.Errorf("flags: %w", err)
	}
	o.command = fs.Args()
	if o.builtin == "" && (len(o.command) == 0 || o.home == "") {
		return o, errors.New("a wrapped guard needs --home and a command after --")
	}
	return o, nil
}

func builtin(o options, in []byte, stdout, stderr io.Writer, d Deps) int {
	var c call
	if err := json.Unmarshal(in, &c); err != nil {
		fmt.Fprintln(stderr, "agentrun hook: unreadable hook input:", err)
		return 1
	}
	dec, err := decide(o, c, d)
	if err != nil {
		fmt.Fprintln(stderr, "agentrun hook:", err)
		return 1
	}
	verdict := hooklog.Allow
	if dec.Deny {
		verdict = hooklog.Deny
		answer := map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": dec.Reason,
		}}
		data, _ := json.Marshal(answer)
		fmt.Fprintln(stdout, string(data))
	}
	return logEvent(o, c.ToolName, verdict, stderr)
}

func decide(o options, c call, d Deps) (Decision, error) {
	switch o.builtin {
	case spec.BuiltinAllow:
		return Decision{}, nil
	case spec.BuiltinBaseline:
		data, err := d.ReadFile(o.specPath)
		if err != nil {
			return Decision{}, fmt.Errorf("reading baseline spec: %w", err)
		}
		guard, err := d.Baseline(data)
		if err != nil {
			return Decision{}, err
		}
		return guard(c.ToolName, c.ToolInput)
	}
	return Decision{}, fmt.Errorf("unknown builtin %q", o.builtin)
}

func wrap(ctx context.Context, o options, in []byte, stdout, stderr io.Writer, d Deps) int {
	res, err := d.Runner.Run(ctx, proc.Cmd{
		Path: o.command[0], Args: o.command[1:], Stdin: string(in), Env: guardEnv(o.home, d.BasePath),
		Dir: o.home, Timeout: d.Timeout, Grace: d.Grace, OutputCap: d.Cap,
	})
	if err != nil {
		fmt.Fprintln(stderr, "agentrun hook:", err)
		return 1
	}
	_, _ = stdout.Write(res.Stdout)
	_, _ = stderr.Write(res.Stderr)
	if o.logPath != "" {
		var c call
		_ = json.Unmarshal(in, &c)
		if code := logEvent(o, c.ToolName, hooklog.ParseVerdict(res.Stdout, res.Exit), stderr); code != 0 {
			return code
		}
	}
	return max(res.Exit, 0)
}

func logEvent(o options, tool, verdict string, stderr io.Writer) int {
	if o.logPath == "" {
		return 0
	}
	if tool == "" {
		tool = "unknown"
	}
	if err := hooklog.Append(o.logPath, hooklog.Event{Tool: tool, Verdict: verdict}); err != nil {
		fmt.Fprintln(stderr, "agentrun hook:", err)
		return 1
	}
	return 0
}

// guardEnv is the whole environment of a wrapped guard: a home below the run
// sandbox and nothing from the real user.
func guardEnv(home, basePath string) []string {
	return []string{
		"HOME=" + home, "PATH=" + basePath, "NO_COLOR=1",
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
	}
}
