package doctor

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
)

// parseVersion extracts the first x.y.z from text.
func (c *Config) parseVersion(s string) ([3]int, bool) {
	m := c.versionRe.FindStringSubmatch(s)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// parseVersion extracts the first x.y.z from text with the embedded pattern.
func parseVersion(s string) ([3]int, bool) {
	c := MustDefaults()
	return c.parseVersion(s)
}

func versionLess(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func formatVersion(v [3]int) string {
	return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
}

func (h *hostChecks) version(ctx context.Context) Result {
	timeout := h.env.VersionTimeout
	if timeout <= 0 {
		timeout = h.cfg.Host.VersionTimeout
	}
	want := h.minVersion()
	command := h.env.ClaudeCommand
	if command == "" {
		command = h.cfg.Host.ClaudeCommand
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := h.env.Runner.Run(ctx, command, h.cfg.Host.VersionArgs...)
	unknown := func(id string, kv ...string) Result {
		return Result{Status: Warn, Detail: h.text(id, kv...), Fix: h.text("version.fix", "want", want)}
	}
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return unknown("version.not_found.detail")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return unknown("version.timeout.detail", "timeout", timeout.String())
	case err != nil:
		return unknown("version.failed.detail", "error", clean(err.Error()))
	}
	got, ok := h.cfg.parseVersion(string(out))
	if !ok {
		return unknown("version.no_number.detail")
	}
	wantV, _ := h.cfg.parseVersion(want)
	if versionLess(got, wantV) {
		return Result{
			Status: Fail, Detail: h.text("version.old.detail", "got", formatVersion(got), "want", want),
			Fix: h.text("version.old.fix"),
		}
	}
	return Result{Status: OK, Detail: h.text("version.ok.detail", "got", formatVersion(got), "want", want)}
}
