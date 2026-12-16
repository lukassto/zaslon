package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/version"
)

// fakeUIHost records what `zaslon ui` would start.
type fakeUIHost struct {
	present map[string]bool
	ran     [][]string
	removed []string
}

func (f *fakeUIHost) Foreground(_ context.Context, bin string, args []string) int {
	f.ran = append(f.ran, append([]string{bin}, args...))
	return 0
}

func (f *fakeUIHost) Remove(p string) error {
	f.removed = append(f.removed, p)
	delete(f.present, p)
	return nil
}
func (f *fakeUIHost) Exists(p string) bool { return f.present[p] }

// fakeUIBinary writes a script that prints the version it is given.
func fakeUIBinary(t *testing.T, h *harness, printed string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	p := filepath.Join(filepath.Dir(h.env.Platform.Binary), "zaslon-ui")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho zaslon-ui "+printed+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUIUpdateArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want []string
	}{
		{nil, []string{"--yes"}},
		{[]string{"--yes"}, []string{"--yes"}},
		{[]string{"-y", "--version", "1.2.3"}, []string{"-y", "--version", "1.2.3"}},
		{[]string{"--check"}, []string{"--check"}},
		{[]string{"--dry-run"}, []string{"--dry-run"}},
		{[]string{"--version", "1.2.3"}, []string{"--version", "1.2.3", "--yes"}},
	}
	for _, tc := range cases {
		if got := uiUpdateArgs(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestUpdateLeavesAMissingUIAlone(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.env.UI = &fakeUIHost{present: map[string]bool{}}
	if code := (updateCmd{shared{Env: h.env}}).updateUI(context.Background(), config.Resolved{}, nil); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if h.out.Len() != 0 {
		t.Fatalf("something was printed for a dashboard that is not installed: %s", h.out)
	}
}

func TestUICommand(t *testing.T) {
	t.Parallel()
	t.Run("not installed", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.env.UI = &fakeUIHost{present: map[string]bool{}}
		if code := h.run("ui"); code != ExitFail {
			t.Fatalf("exit %d", code)
		}
		h.mustContain("stderr", h.errb.String(), "zaslon ui install")
	})
	t.Run("version mismatch", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		bin := fakeUIBinary(t, h, "0.0.1-other")
		h.env.UI = &fakeUIHost{present: map[string]bool{bin: true}}
		if code := h.run("ui"); code != ExitFail {
			t.Fatalf("exit %d", code)
		}
		h.mustContain("stderr", h.errb.String(), "zaslon update")
	})
	t.Run("starts with the resolved places and the flags", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		bin := fakeUIBinary(t, h, version.Version)
		host := &fakeUIHost{present: map[string]bool{bin: true}}
		h.env.UI = host
		if code := h.run("ui", "--no-open", "--port", "47650"); code != ExitOK {
			t.Fatalf("exit %d: %s", code, h.errb.String())
		}
		if len(host.ran) != 1 {
			t.Fatalf("ran %v", host.ran)
		}
		got := host.ran[0]
		for _, want := range []string{"--state-dir", "--audit-file", "--config-dir", "--policy-file", "--zaslon-version", version.Version, "--managed-config", "--no-open", "47650"} {
			if !slices.Contains(got, want) {
				t.Errorf("arguments lack %q: %v", want, got)
			}
		}
		for _, a := range got {
			if strings.Contains(a, "?t=") {
				t.Errorf("no link or ticket belongs on a command line: %q", a)
			}
		}
	})
	t.Run("bad flags", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.env.UI = &fakeUIHost{present: map[string]bool{}}
		if code := h.run("ui", "--port", "99999"); code != ExitUsage {
			t.Fatalf("exit %d", code)
		}
		if code := h.run("ui", "--host", "0.0.0.0"); code != ExitUsage {
			t.Fatalf("a host flag must not exist, exit %d", code)
		}
	})
	t.Run("uninstall removes only the binary", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		bin := filepath.Join(filepath.Dir(h.env.Platform.Binary), "zaslon-ui")
		host := &fakeUIHost{present: map[string]bool{bin: true}}
		h.env.UI = host
		if code := h.run("ui", "uninstall"); code != ExitOK {
			t.Fatalf("exit %d: %s", code, h.errb.String())
		}
		if !slices.Equal(host.removed, []string{bin}) {
			t.Fatalf("removed %v", host.removed)
		}
	})
	t.Run("no host", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		if code := h.run("ui"); code != ExitFail {
			t.Fatalf("exit %d", code)
		}
	})
}
