package guard

import (
	"time"
)

// Matcher asks the guard whether a request deserves a suggestion. It gets the
// hook's own input and returns what `learn --match --format json` would have
// printed and its exit code. The guard lives in the same program, so the
// command layer passes the real call in; tests pass a fake.
type Matcher func(hookJSON []byte) (exitCode int, stdout []byte, err error)

type outcome struct {
	code int
	out  []byte
	err  error
}

// Match runs m with a hard budget. A slow answer, a failure or an odd
// document all mean no suggestion; the state is a fixed name, never request text.
func Match(m Matcher, hookJSON []byte, budget time.Duration, now func() time.Time) Result {
	start := now()
	done := make(chan outcome, 1)
	go func() {
		code, out, err := m(hookJSON)
		done <- outcome{code, out, err}
	}()
	var o outcome
	select {
	case o = <-done:
	case <-time.After(budget):
		return Result{State: StateTimeout, MS: elapsed(now, start)}
	}
	if o.err != nil {
		return Result{State: StateExecError, MS: elapsed(now, start)}
	}
	s, state := ParseMatch(o.code, o.out)
	return Result{Suggestion: s, State: state, MS: elapsed(now, start)}
}

func elapsed(now func() time.Time, start time.Time) int {
	return max(0, int(now().Sub(start).Milliseconds()))
}

// Env returns only the allowed variables that are set: the guard run by the
// window never sees the rest, so no agent marker of the host session reaches it.
func Env(getenv func(string) string, names []string) map[string]string {
	out := map[string]string{}
	for _, n := range names {
		if v := getenv(n); v != "" {
			out[n] = v
		}
	}
	return out
}
