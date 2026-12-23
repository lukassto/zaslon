package cli

import (
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/held"
)

const relHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// holdCall writes a held call of the session, as the hook does.
func holdCall(t *testing.T, store *taint.Store, session, hash string, at time.Time) string {
	t.Helper()
	err := store.UpdateSidecar(session, held.Suffix, func(old []byte) ([]byte, error) {
		rec, err := held.Parse(old)
		if err != nil {
			return nil, err
		}
		return rec.Hold(at, time.Hour, held.Entry{Hash: hash, Tool: "Bash", Rule: "secrets.session-secret-egress"}).Encode()
	})
	if err != nil {
		t.Fatal(err)
	}
	return held.ID(taint.SessionID(session), hash)
}

func releasedUntil(t *testing.T, store *taint.Store, session string) int64 {
	t.Helper()
	data, err := store.ReadSidecar(session, held.Suffix)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := held.Parse(data)
	if err != nil || len(rec.Entries) != 1 {
		t.Fatalf("record: %+v %v", rec, err)
	}
	return rec.Entries[0].Until
}

func TestTaintRelease(t *testing.T) {
	t.Parallel()
	t.Run("one call after a yes on the terminal", func(t *testing.T) {
		h, store := taintHarness(t)
		id := holdCall(t, store, "raw-session-one", relHash, h.env.Now())
		if code := h.run("taint", "release", id[:8]); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		h.mustContain("stdout", h.out.String(), "Release one Bash call", "Released call "+id[:8]+" once for 5m")
		if got, want := releasedUntil(t, store, "raw-session-one"), time.Now().Add(5*time.Minute).Unix(); got < want-30 || got > want+30 {
			t.Errorf("until = %d, want about %d", got, want)
		}
		if st, _ := store.Get("raw-session-one"); !st.Tainted {
			t.Error("the session must stay tainted")
		}
		h.mustContain("audit", readFile(t, h.auditPath()), `"event":"taint_release"`, `"input_sha256":"`+relHash+`"`)
	})
	t.Run("a no releases nothing", func(t *testing.T) {
		h, store := taintHarness(t)
		id := holdCall(t, store, "raw-session-one", relHash, h.env.Now())
		h.env.Tty = ttyWith("n\n")
		if code := h.run("taint", "release", id[:8]); code != ExitFail {
			t.Fatalf("code %d", code)
		}
		if releasedUntil(t, store, "raw-session-one") != 0 {
			t.Error("released")
		}
	})
	t.Run("a longer prefix works, a short or unknown one does not", func(t *testing.T) {
		h, store := taintHarness(t)
		id := holdCall(t, store, "raw-session-one", relHash, h.env.Now())
		if code := h.run("taint", "release", id[:7]); code == 0 {
			t.Error("a prefix of 7 characters was accepted")
		}
		if code := h.run("taint", "release", "00000000"); code == 0 {
			t.Error("an unknown id was accepted")
		}
		h.mustContain("stderr", h.errb.String(), "No held call starts with")
		if code := h.run("taint", "release", id[:20]); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
	})
	t.Run("an expired held call is gone", func(t *testing.T) {
		h, store := taintHarness(t)
		id := holdCall(t, store, "raw-session-one", relHash, h.env.Now().Add(-2*time.Hour))
		if code := h.run("taint", "release", id[:8]); code == 0 {
			t.Error("released a call older than taint.held_call_window")
		}
	})
	t.Run("the same input in two sessions has two ids", func(t *testing.T) {
		h, store := taintHarness(t)
		ids := []string{
			holdCall(t, store, "raw-session-one", relHash, h.env.Now()),
			holdCall(t, store, "raw-session-two", relHash, h.env.Now()),
		}
		// The same input in two sessions has two ids, so their first 8 characters differ.
		if ids[0][:8] == ids[1][:8] {
			t.Fatal("ids of two sessions collide")
		}
		if code := h.run("taint", "release", ids[0][:8]); code != 0 {
			t.Fatalf("code %d %s", code, h.errb)
		}
		if releasedUntil(t, store, "raw-session-one") == 0 {
			t.Error("the named session was not released")
		}
		data, _ := store.ReadSidecar("raw-session-two", held.Suffix)
		rec, _ := held.Parse(data)
		if rec.Entries[0].Until != 0 {
			t.Error("the other session was released")
		}
	})
}

func TestTaintReleaseRefusesInAgentSession(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT"} {
		t.Run(name, func(t *testing.T) {
			h, store := taintHarness(t)
			id := holdCall(t, store, "raw-session-one", relHash, h.env.Now())
			h.vars[name] = "1"
			if code := h.run("taint", "release", id[:8]); code != ExitFail {
				t.Fatalf("code %d", code)
			}
			h.mustContain("stderr", h.errb.String(), "refuses to run in an agent session")
			if releasedUntil(t, store, "raw-session-one") != 0 {
				t.Error("released from an agent session")
			}
		})
	}
}

func TestTaintReleaseNeedsATerminal(t *testing.T) {
	t.Parallel()
	h, store := taintHarness(t)
	id := holdCall(t, store, "raw-session-one", relHash, h.env.Now())
	h.env.Tty = nil
	if code := h.run("taint", "release", id[:8]); code != ExitFail {
		t.Fatalf("code %d", code)
	}
	if releasedUntil(t, store, "raw-session-one") != 0 {
		t.Error("released without a terminal")
	}
}

// TestTaintReleaseAmbiguousPrefix finds two held calls of two sessions whose
// ids share their first 8 characters (about 80000 tries) and checks that the
// short id releases neither, and that a longer one releases exactly one.
func TestTaintReleaseAmbiguousPrefix(t *testing.T) {
	t.Parallel()
	h, store := taintHarness(t)
	sessions := [2]string{"raw-session-one", "raw-session-two"}
	seen := map[string]string{}
	var hashes [2]string
	for i := 0; hashes[0] == ""; i++ {
		hash := audit.HashInput([]byte(itoa(i)))
		for s, name := range sessions {
			key := held.ID(taint.SessionID(name), hash)[:8]
			if other, ok := seen[key]; ok && other != name {
				hashes[s], hashes[1-s] = hash, other[len(name):]
			}
			seen[key] = name + hash
		}
		if i > 2_000_000 {
			t.Fatal("no collision found")
		}
	}
	for s, name := range sessions {
		holdCall(t, store, name, hashes[s], h.env.Now())
	}
	prefix := held.ID(taint.SessionID(sessions[0]), hashes[0])[:8]
	if code := h.run("taint", "release", prefix); code != ExitFail {
		t.Fatalf("code %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "2 held calls start with this id")
	for _, name := range sessions {
		if releasedUntil(t, store, name) != 0 {
			t.Errorf("%s was released by an ambiguous id", name)
		}
	}
	full := held.ID(taint.SessionID(sessions[0]), hashes[0])[:16]
	if code := h.run("taint", "release", full); code != 0 {
		t.Fatalf("code %d %s", code, h.errb)
	}
	if releasedUntil(t, store, sessions[0]) == 0 || releasedUntil(t, store, sessions[1]) != 0 {
		t.Error("the longer id did not pick exactly one call")
	}
}
