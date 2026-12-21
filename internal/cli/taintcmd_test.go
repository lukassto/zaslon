package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/taint"
)

// taintHarness has a state directory with two tainted sessions. The raw ids
// contain a marker so a test can prove they are never printed.
func taintHarness(t *testing.T) (*harness, *taint.Store) {
	t.Helper()
	h := newHarness(t)
	store, err := taint.Open(h.vars["ZASLON_STATE_DIR"])
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Mark("raw-session-one", taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	if err := store.Mark("raw-session-two", taint.Source{Kind: taint.KindFile, Ref: "outside-project", Tier: taint.TierSemi}); err != nil {
		t.Fatal(err)
	}
	h.env.Now = time.Now
	return h, store
}

func ttyWith(answer string) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(answer)), nil }
}

func TestTaintListAndStatus(t *testing.T) {
	t.Parallel()
	h, _ := taintHarness(t)
	if code := h.run("taint", "list"); code != 0 {
		t.Fatalf("list: %d %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("stdout", out, "SESSION", "untrusted", "web:WebFetch", "semi", "file:outside-project", "0s")
	h.mustNotContain("stdout", out, "raw-session")
	h.mustContain("stdout", out, taint.SessionID("raw-session-one")[:shortID])

	if code := h.run("taint", "status"); code != 2 || !strings.Contains(h.errb.String(), "2 sessions") {
		t.Errorf("ambiguous status: %d %s", code, h.errb)
	}
	if code := h.run("taint", "status", "--session", "raw-session-one"); code != 0 {
		t.Fatalf("status: %d %s", code, h.errb)
	}
	h.mustContain("stdout", h.out.String(), "tier: untrusted", "source: web WebFetch (untrusted)", "last marked: ")
	h.mustNotContain("stdout", h.out.String(), "raw-session")
	if code := h.run("taint", "status", "--session", "nobody"); code != 0 || !strings.Contains(h.out.String(), "no taint state") {
		t.Errorf("clean status: %d %s", code, h.out)
	}
	if code := h.run("taint", "status", "extra"); code != 2 {
		t.Errorf("extra arg: %d", code)
	}
	if code := h.run("taint", "list", "extra"); code != 2 {
		t.Errorf("list extra arg: %d", code)
	}
}

func TestTaintStatusOnlySessionAndEmpty(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	if code := h.run("taint", "list"); code != 0 || !strings.Contains(h.out.String(), "No session has taint state") {
		t.Errorf("empty list: %d %s", code, h.out)
	}
	if code := h.run("taint", "status"); code != 0 || !strings.Contains(h.out.String(), "No session has taint state") {
		t.Errorf("empty status: %d %s", code, h.out)
	}
	store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
	_ = store.Mark("only", taint.Source{Kind: "k", Ref: "r", Tier: taint.TierSemi})
	if code := h.run("taint", "status"); code != 0 || !strings.Contains(h.out.String(), "tier: semi") {
		t.Errorf("single status: %d %s", code, h.out)
	}
}

func TestTaintListShowsDamagedState(t *testing.T) {
	t.Parallel()
	h, store := taintHarness(t)
	dir := h.vars["ZASLON_STATE_DIR"]
	_ = store
	name := filepath.Join(dir, taint.SessionID("bad")+".json")
	if err := os.WriteFile(name, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.run("taint", "list")
	h.mustContain("stdout", h.out.String(), "unreadable")
	if code := h.run("taint", "status", "--session", "bad"); code != 0 {
		t.Fatalf("status: %d", code)
	}
	h.mustContain("stdout", h.out.String(), "state: unreadable, treated as untrusted", "tier: unreadable")
}

func TestTaintClear(t *testing.T) {
	t.Parallel()
	t.Run("one session after a yes on the terminal", func(t *testing.T) {
		h, store := taintHarness(t)
		h.env.Tty = ttyWith("y\n")
		if code := h.run("taint", "clear", "--session", "raw-session-one"); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "Clear the taint of this session?", "Cleared the taint of session "+taint.SessionID("raw-session-one")[:shortID])
		if st, _ := store.Get("raw-session-one"); st.Tainted {
			t.Error("still tainted")
		}
		if st, _ := store.Get("raw-session-two"); !st.Tainted {
			t.Error("the other session must stay")
		}
	})
	t.Run("the session hash that the dashboard shows", func(t *testing.T) {
		h, store := taintHarness(t)
		h.env.Tty = ttyWith("y\n")
		hash := taint.SessionID("raw-session-one")[:32]
		if code := h.run("taint", "clear", "--session", hash); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "Cleared the taint of session "+hash[:shortID])
		if st, _ := store.Get("raw-session-one"); st.Tainted {
			t.Error("still tainted")
		}
		if st, _ := store.Get("raw-session-two"); !st.Tainted {
			t.Error("the other session must stay")
		}
	})
	t.Run("a hash shorter than the minimum clears nothing", func(t *testing.T) {
		h, store := taintHarness(t)
		h.env.Tty = ttyWith("y\n")
		if code := h.run("taint", "clear", "--session", taint.SessionID("raw-session-one")[:7]); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		if l, _ := store.List(); len(l) != 2 {
			t.Errorf("left: %+v", l)
		}
	})
	t.Run("all with --yes", func(t *testing.T) {
		h, store := taintHarness(t)
		if code := h.run("taint", "clear", "--all", "--yes"); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "Cleared the taint of 2 sessions")
		if l, _ := store.List(); len(l) != 0 {
			t.Errorf("left: %+v", l)
		}
	})
	t.Run("a no keeps the state", func(t *testing.T) {
		h, store := taintHarness(t)
		h.env.Tty = ttyWith("n\n")
		if code := h.run("taint", "clear", "--all"); code != 1 {
			t.Fatalf("code %d", code)
		}
		h.mustContain("stdout", h.out.String(), "every session")
		h.mustContain("stderr", h.errb.String(), "Nothing cleared")
		if l, _ := store.List(); len(l) != 2 {
			t.Errorf("state was removed: %+v", l)
		}
	})
	t.Run("stdin cannot answer", func(t *testing.T) {
		h, store := taintHarness(t)
		h.env.Tty = nil
		h.stdin("y\n")
		if code := h.run("taint", "clear", "--all"); code != 1 {
			t.Fatalf("code %d", code)
		}
		h.mustContain("stderr", h.errb.String(), "needs a terminal")
		if l, _ := store.List(); len(l) != 2 {
			t.Error("state was removed")
		}
	})
	t.Run("terminal cannot be opened", func(t *testing.T) {
		h, _ := taintHarness(t)
		h.env.Tty = func() (io.ReadCloser, error) { return nil, errors.New("no tty") }
		if code := h.run("taint", "clear", "--all"); code != 1 {
			t.Fatalf("code %d", code)
		}
		h.mustContain("stderr", h.errb.String(), "needs a terminal")
	})
}

func TestTaintClearRefusesInAgentSession(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"} {
		t.Run(name, func(t *testing.T) {
			h, store := taintHarness(t)
			h.vars[name] = "1"
			h.env.Tty = ttyWith("y\n")
			if code := h.run("taint", "clear", "--all", "--yes"); code != 1 {
				t.Fatalf("code %d", code)
			}
			h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session", name)
			if l, _ := store.List(); len(l) != 2 {
				t.Error("state was removed")
			}
		})
	}
	h, _ := taintHarness(t)
	h.vars["CLAUDECODE"] = "1"
	if code := h.run("taint", "list"); code != 0 {
		t.Errorf("read only commands stay available: %d", code)
	}
}

func TestTaintUsageAndErrors(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	for name, args := range map[string][]string{
		"no subcommand":   {"taint"},
		"unknown":         {"taint", "wipe"},
		"clear both":      {"taint", "clear", "--all", "--session", "x"},
		"clear extra":     {"taint", "clear", "--all", "x"},
		"clear bad flag":  {"taint", "clear", "--nope"},
		"status bad flag": {"taint", "status", "--nope"},
	} {
		if code := h.run(args...); code != 2 || !strings.Contains(h.errb.String(), "usage: zaslon taint") {
			t.Errorf("%s: %d %s", name, code, h.errb)
		}
	}
	for _, args := range [][]string{{"taint", "-h"}, {"taint", "list", "-h"}, {"taint", "clear", "-h"}} {
		if code := h.run(args...); code != 0 || !strings.Contains(h.out.String(), "usage: zaslon taint") {
			t.Errorf("%v: %d", args, code)
		}
	}
}

func TestTaintStateDirFailures(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	delete(h.vars, "ZASLON_STATE_DIR")
	h.env.StateDir = func() (string, error) { return "", errBoom }
	if code := h.run("taint", "list"); code != 1 {
		t.Errorf("state dir error: %d", code)
	}
	h.env.StateDir = func() (string, error) { return "relative-but-file", nil }
	file := filepath.Join(h.root, "afile")
	writeReal(t, file, "x")
	h.env.StateDir = func() (string, error) { return file, nil }
	if code := h.run("taint", "list"); code != 1 {
		t.Errorf("unsafe dir: %d", code)
	}
	h.setConfig("update:\n  check: [broken\n")
	if code := h.run("taint", "list"); code != 1 {
		t.Errorf("broken config: %d", code)
	}
}

func TestTaintAge(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	c := taintCmd{shared: shared{Env: h.env}}
	now := h.env.Now()
	for d, want := range map[time.Duration]string{-time.Hour: "0s", 5 * time.Second: "5s", 3 * time.Minute: "3m", 5 * time.Hour: "5h", 49 * time.Hour: "2d"} {
		if got := c.age(taint.Entry{Modified: now.Add(-d)}); got != want {
			t.Errorf("age(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestTaintClearStoreErrors(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the harness fakes a POSIX host (slash paths, mode bits, GOOS linux)")
	}
	h, _ := taintHarness(t)
	dir := h.vars["ZASLON_STATE_DIR"]
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if code := h.run("taint", "clear", "--all", "--yes"); code == 0 && os.Geteuid() != 0 {
		t.Error("an unwritable state directory must fail")
	}
}

func TestTaintListShowsDecay(t *testing.T) {
	t.Parallel()
	h, store := taintHarness(t)
	if err := store.Mark("raw-session-secret", taint.Source{Kind: "session-secret", Ref: "x", Tier: taint.TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	if code := h.run("taint", "list"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "DECAY", "decays in 29m", "does not decay: session-secret")
	h.out.Reset()
	if code := h.run("taint", "status", "--session", "raw-session-one"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "decay: decays in 29m")
}

func TestTaintListDecayDisabled(t *testing.T) {
	t.Parallel()
	h, _ := taintHarness(t)
	h.vars["ZASLON_TAINT_DECAY"] = "0"
	if code := h.run("taint", "list"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "does not decay: disabled")
}
