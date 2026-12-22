package cli

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/taint"
)

var (
	webSrc    = taint.Source{Kind: taint.KindWeb, Ref: "WebFetch", Tier: taint.TierUntrusted}
	secretSrc = taint.Source{Kind: "session-secret", Ref: "ab12cd34", Tier: taint.TierUntrusted}
	fileSrc   = taint.Source{Kind: taint.KindFile, Ref: "outside-project", Tier: taint.TierSemi}
)

// ageSession moves the modification time of a session file into the past.
func ageSession(t *testing.T, h *harness, session string, by time.Duration) {
	t.Helper()
	p := filepath.Join(h.vars["ZASLON_STATE_DIR"], taint.SessionID(session)+".json")
	at := time.Now().Add(-by)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func markWith(t *testing.T, store *taint.Store, session, project string, src taint.Source) {
	t.Helper()
	if err := store.Mark(session, src, taint.WithProject(project)); err != nil {
		t.Fatal(err)
	}
}

// listHarness has an old semi session, a fresh untrusted one with a project,
// and a fresh one that holds a secret and was blocked.
func listHarness(t *testing.T) (*harness, *taint.Store) {
	t.Helper()
	h := newHarness(t)
	store, err := taint.Open(h.vars["ZASLON_STATE_DIR"])
	if err != nil {
		t.Fatal(err)
	}
	markWith(t, store, "old-semi", "oldproj", fileSrc)
	ageSession(t, h, "old-semi", 72*time.Hour)
	markWith(t, store, "fresh-web", "zaslon", webSrc)
	// A minute older, so "newest first" does not depend on the mtime granularity
	// of the file system.
	ageSession(t, h, "fresh-web", time.Minute)
	markWith(t, store, "blocked-secret", "a-very-long-project-name", secretSrc)
	if err := store.Block("blocked-secret"); err != nil {
		t.Fatal(err)
	}
	h.env.Now = time.Now
	return h, store
}

func TestTaintListHidesOldSessionsAndShowsProjectAndFlag(t *testing.T) {
	t.Parallel()
	h, _ := listHarness(t)
	if code := h.run("taint", "list"); code != 0 {
		t.Fatalf("exit %d %s", code, h.errb)
	}
	out := h.out.String()
	h.mustContain("stdout", out, "SESSION", "PROJECT", "LAST", "FLAG", "zaslon", "a-very-long-p~", "blocked,secret", "Older than 1d and not shown: 1", "taint list --all")
	h.mustNotContain("stdout", out, "oldproj", "raw-")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 {
		t.Fatalf("want header, two rows and the hint, got %d lines:\n%s", len(lines), out)
	}

	h.out.Reset()
	if code := h.run("taint", "list", "--all"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	h.mustContain("stdout", h.out.String(), "oldproj", "3d")
	h.mustNotContain("stdout", h.out.String(), "older than")
}

func TestTaintListNewestFirst(t *testing.T) {
	t.Parallel()
	h, store := listHarness(t)
	markWith(t, store, "oldest-recent", "first", webSrc)
	ageSession(t, h, "oldest-recent", 5*time.Hour)
	if code := h.run("taint", "list"); code != 0 {
		t.Fatal(h.errb)
	}
	out := h.out.String()
	if i, j := strings.Index(out, "first"), strings.Index(out, "zaslon"); i < 0 || j < 0 || i < j {
		t.Errorf("the older session is listed before the newer one:\n%s", out)
	}
}

func TestTaintListNothingRecent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
	markWith(t, store, "ancient", "p", fileSrc)
	ageSession(t, h, "ancient", 100*time.Hour)
	h.env.Now = time.Now
	if code := h.run("taint", "list"); code != 0 {
		t.Fatal(h.errb)
	}
	h.mustContain("stdout", h.out.String(), "No session was active in the last 1d", "Older sessions with state: 1", "--all")
}

func TestTaintListTruncatesSources(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
	for _, ref := range []string{"a", "b", "c", "d", "e"} {
		markWith(t, store, "many", "p", taint.Source{Kind: "file", Ref: ref, Tier: taint.TierSemi})
	}
	markWith(t, store, "many", "p", taint.Source{Kind: "web", Ref: strings.Repeat("h", 80), Tier: taint.TierUntrusted})
	h.env.Now = time.Now
	if code := h.run("taint", "list"); code != 0 {
		t.Fatal(h.errb)
	}
	out := h.out.String()
	// The least trusted source comes first, cut to its width, and the rest is counted.
	h.mustContain("stdout", out, "web:"+strings.Repeat("h", sourceWidth-len("web:")-1)+"~", "+3 more")
	h.mustNotContain("stdout", out, "file:d", "file:e")
}

func TestTaintListJSONHasEverySession(t *testing.T) {
	t.Parallel()
	h, _ := listHarness(t)
	if code := h.run("taint", "list", "--json"); code != 0 {
		t.Fatal(h.errb)
	}
	var items []struct {
		Session   string `json:"session"`
		Project   string `json:"project"`
		Tier      string `json:"tier"`
		LastSecs  int64  `json:"last_seconds"`
		Blocked   bool   `json:"blocked"`
		BlockedAt string `json:"blocked_at"`
		Secret    bool   `json:"secret"`
		Recent    bool   `json:"recent"`
		Sources   []struct{ Kind, Ref, Tier string }
	}
	if err := json.Unmarshal(h.out.Bytes(), &items); err != nil {
		t.Fatalf("%v\n%s", err, h.out)
	}
	if len(items) != 3 {
		t.Fatalf("%d items, want all 3 sessions", len(items))
	}
	by := map[string]int{}
	for i, it := range items {
		by[it.Project] = i
		if len(it.Session) != 64 || len(it.Sources) == 0 {
			t.Errorf("incomplete item %+v", it)
		}
	}
	old, blocked := items[by["oldproj"]], items[by["a-very-long-project-name"]]
	if old.Recent || old.LastSecs < 71*3600 || old.Tier != "semi" {
		t.Errorf("old = %+v", old)
	}
	if !blocked.Blocked || !blocked.Secret || blocked.BlockedAt == "" || !blocked.Recent {
		t.Errorf("blocked = %+v", blocked)
	}
	h.mustNotContain("stdout", h.out.String(), "raw-", "blocked-secret")

	empty := newHarness(t)
	if code := empty.run("taint", "list", "--json"); code != 0 || strings.TrimSpace(empty.out.String()) != "[]" {
		t.Errorf("empty json: %d %q", code, empty.out)
	}
}

func TestTaintListRichShowsTheMark(t *testing.T) {
	t.Parallel()
	h, _ := listHarness(t)
	h.env.Platform.StdoutTTY = true
	h.vars["TERM"] = "xterm-256color"
	if code := h.run("taint", "list"); code != 0 {
		t.Fatal(h.errb)
	}
	out := h.out.String()
	h.mustContain("stdout", out, "zaslon taint list", "2 of 3 sessions", "blocked,secret", "\x1b[")
}

func TestTaintStatusShowsTheProject(t *testing.T) {
	t.Parallel()
	h, _ := listHarness(t)
	if code := h.run("taint", "status", "--session", "fresh-web"); code != 0 {
		t.Fatal(h.errb)
	}
	h.mustContain("stdout", h.out.String(), "project: zaslon")
}

func TestTaintClearByPrefix(t *testing.T) {
	t.Parallel()
	t.Run("a unique prefix of 8", func(t *testing.T) {
		h, store := listHarness(t)
		h.env.Tty = ttyWith("y\n")
		id := taint.SessionID("fresh-web")
		if code := h.run("taint", "clear", "--session", id[:8]); code != 0 {
			t.Fatalf("%d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "Cleared the taint of session "+id[:shortID])
		if _, ok := store.Inspect("fresh-web"); ok {
			t.Error("still there")
		}
		if l, _ := store.List(); len(l) != 2 {
			t.Errorf("left %d", len(l))
		}
	})
	t.Run("an ambiguous prefix lists the matches and clears nothing", func(t *testing.T) {
		h := newHarness(t)
		store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
		// Find two sessions whose ids start with the same character.
		var first, second string
		seen := map[byte]string{}
		for i := range 200 {
			name := "s" + itoa(i)
			id := taint.SessionID(name)
			if prev, ok := seen[id[0]]; ok {
				first, second = prev, name
				break
			}
			seen[id[0]] = name
		}
		markWith(t, store, first, "p-one", webSrc)
		markWith(t, store, second, "p-two", webSrc)
		h.env.Tty = ttyWith("y\n")
		h.env.Now = time.Now
		// The session ids that share one hex digit give a prefix of length 1,
		// below the minimum, so build the longest shared prefix by hand.
		a, b := taint.SessionID(first), taint.SessionID(second)
		n := 0
		for a[n] == b[n] {
			n++
		}
		if n < store.MinPrefix() {
			t.Skipf("the two ids share only %d digits", n)
		}
		if code := h.run("taint", "clear", "--session", a[:n]); code != 1 {
			t.Fatalf("code %d", code)
		}
		h.mustContain("stderr", h.errb.String(), "2 sessions start with this id", "p-one", "p-two")
		if l, _ := store.List(); len(l) != 2 {
			t.Error("a session was cleared")
		}
	})
	t.Run("a prefix without a session is not an error", func(t *testing.T) {
		h, store := listHarness(t)
		h.env.Tty = ttyWith("y\n")
		if code := h.run("taint", "clear", "--session", "00000000"); code != 0 {
			t.Fatalf("%d %s", code, h.errb)
		}
		if l, _ := store.List(); len(l) != 3 {
			t.Error("a session was cleared")
		}
	})
}

// A secret that a session read blocks its egress. Clearing the session must
// remove the stored fingerprints and the session-secret source with it.
func TestTaintClearRemovesTheSessionSecret(t *testing.T) {
	t.Parallel()
	h, store := listHarness(t)
	if err := store.UpdateSidecar("blocked-secret", ".fp", func([]byte) ([]byte, error) { return []byte("x"), nil }); err != nil {
		t.Fatal(err)
	}
	h.env.Tty = ttyWith("y\n")
	if code := h.run("taint", "clear", "--session", "blocked-secret"); code != 0 {
		t.Fatalf("%d %s", code, h.errb)
	}
	if data, _ := store.ReadSidecar("blocked-secret", ".fp"); data != nil {
		t.Error("the fingerprints survived")
	}
	if st, _ := store.Get("blocked-secret"); st.Tainted || len(st.Sources) != 0 {
		t.Errorf("the session-secret source survived: %+v", st)
	}
}

func TestTaintClearPicker(t *testing.T) {
	t.Parallel()
	t.Run("pick, confirm, clear", func(t *testing.T) {
		h, store := listHarness(t)
		h.env.Tty = ttyWith("1\ny\n")
		if code := h.run("taint", "clear"); code != 0 {
			t.Fatalf("%d %s", code, h.errb)
		}
		out := h.out.String()
		h.mustContain("stdout", out, "2 ", "zaslon", "a-very-long-p~", "blocked,secret", "Number of the session", "Clear the taint of this session?", "Cleared the taint of session")
		h.mustNotContain("stdout", out, "oldproj")
		// Both fresh sessions are candidates. The newest one is number 1.
		if _, ok := store.Inspect("blocked-secret"); ok {
			t.Error("the newest session is number 1 and must be gone")
		}
		if _, ok := store.Inspect("fresh-web"); !ok {
			t.Error("the other session must stay")
		}
	})
	t.Run("a no keeps the state", func(t *testing.T) {
		h, store := listHarness(t)
		h.env.Tty = ttyWith("1\nn\n")
		if code := h.run("taint", "clear"); code != 1 {
			t.Fatalf("%d", code)
		}
		h.mustContain("stderr", h.errb.String(), "Nothing cleared")
		if l, _ := store.List(); len(l) != 3 {
			t.Error("state was removed")
		}
	})
	t.Run("bad answers cancel", func(t *testing.T) {
		for _, answer := range []string{"\n", "0\n", "9\n", "x\n"} {
			h, store := listHarness(t)
			h.env.Tty = ttyWith(answer + "y\n")
			if code := h.run("taint", "clear"); code != 1 {
				t.Errorf("%q: %d", answer, code)
			}
			if l, _ := store.List(); len(l) != 3 {
				t.Errorf("%q: state was removed", answer)
			}
		}
	})
	t.Run("without a terminal --session is required", func(t *testing.T) {
		for name, tty := range map[string]func() (io.ReadCloser, error){
			"none":   nil,
			"broken": func() (io.ReadCloser, error) { return nil, errors.New("no tty") },
		} {
			h, store := listHarness(t)
			h.env.Tty = tty
			h.stdin("1\ny\n")
			if code := h.run("taint", "clear"); code != 2 {
				t.Errorf("%s: %d", name, code)
			}
			h.mustContain("stderr", h.errb.String(), "needs --session ID or --all", "usage: zaslon taint")
			if l, _ := store.List(); len(l) != 3 {
				t.Errorf("%s: state was removed", name)
			}
		}
	})
	t.Run("nothing to pick", func(t *testing.T) {
		h := newHarness(t)
		store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
		markWith(t, store, "semi-only", "p", fileSrc)
		h.env.Tty = ttyWith("1\ny\n")
		h.env.Now = time.Now
		if code := h.run("taint", "clear"); code != 0 {
			t.Fatalf("%d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "No session that is untrusted or blocked", "--all")
		if l, _ := store.List(); len(l) != 1 {
			t.Error("a session was cleared")
		}
	})
	t.Run("--yes cannot pick", func(t *testing.T) {
		h, _ := listHarness(t)
		h.env.Tty = ttyWith("1\ny\n")
		if code := h.run("taint", "clear", "--yes"); code != 2 {
			t.Errorf("%d", code)
		}
	})
	t.Run("an agent session cannot pick", func(t *testing.T) {
		h, store := listHarness(t)
		h.vars["CLAUDECODE"] = "1"
		h.env.Tty = ttyWith("1\ny\n")
		if code := h.run("taint", "clear"); code != 1 {
			t.Fatalf("%d", code)
		}
		h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session")
		if l, _ := store.List(); len(l) != 3 {
			t.Error("state was removed")
		}
	})
	t.Run("a long list is cut", func(t *testing.T) {
		h := newHarness(t)
		store, _ := taint.Open(h.vars["ZASLON_STATE_DIR"])
		for i := range pickMax + 3 {
			markWith(t, store, "u"+itoa(i), "p"+itoa(i), webSrc)
		}
		h.env.Tty = ttyWith("\n")
		h.env.Now = time.Now
		h.run("taint", "clear")
		h.mustContain("stdout", h.out.String(), "3 more")
	})
}

func TestTaintCutAndLabels(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"abc": "abc", "abcdefghi": "abcdefghi", "abcdefghij": "abcdefgh~", "äöüäöüäöüä": "äöüäöüäö~"} {
		if got := cut(in, 9); got != want {
			t.Errorf("cut(%q) = %q, want %q", in, got, want)
		}
	}
	if projectLabel(taint.Entry{}) != noProject || projectLabel(taint.Entry{State: taint.State{Project: "x"}}) != "x" {
		t.Error("projectLabel")
	}
}
