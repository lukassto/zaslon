package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/cli"
)

// runConfirmed runs a command that weakens protection with the real wiring
// and a terminal whose person types "y". The binary cannot do this itself in
// a test: it asks on /dev/tty, which a test process does not have, and no
// variable or flag may replace it. Environment and directories are those of
// the sandbox.
func (s sandbox) runConfirmed(t *testing.T, extra []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	vars := map[string]string{}
	for _, kv := range append(s.env(), extra...) {
		k, v, _ := strings.Cut(kv, "=")
		vars[k] = v
	}
	t.Setenv("HOME", vars["HOME"])
	t.Setenv("XDG_CONFIG_HOME", vars["XDG_CONFIG_HOME"])
	t.Chdir(s.project)
	env, err := buildEnv("")
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	env.Out, env.Err = &out, &errb
	env.In = strings.NewReader("")
	env.Getenv = func(k string) string { return vars[k] }
	env.Tty = func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("y\n")), nil }
	code = cli.Run(t.Context(), env, args)
	return out.String(), errb.String(), code
}
