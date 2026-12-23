package held

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var (
	t0   = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	hash = strings.Repeat("ab", 32)
)

func TestHoldReleaseConsume(t *testing.T) {
	rec := Record{}.Hold(t0, time.Hour, Entry{Hash: hash, Tool: "Bash", Rule: "r"})
	if _, ok := rec.Consume(t0, hash); ok {
		t.Fatal("consumed without a release")
	}
	rec, ok := rec.Release(t0, time.Hour, hash, t0.Add(5*time.Minute))
	if !ok {
		t.Fatal("release refused")
	}
	if _, ok := rec.Consume(t0.Add(5*time.Minute), hash); ok {
		t.Error("consumed at the end of the window")
	}
	rec, ok = rec.Consume(t0.Add(time.Minute), hash)
	if !ok || len(rec.Entries) != 0 {
		t.Fatalf("consume: %v %+v", ok, rec)
	}
	if _, ok := rec.Consume(t0.Add(time.Minute), hash); ok {
		t.Error("used twice")
	}
}

func TestHoldKeepsAReleaseAndDropsOldEntries(t *testing.T) {
	rec := Record{}.Hold(t0, time.Hour, Entry{Hash: hash})
	rec, _ = rec.Release(t0, time.Hour, hash, t0.Add(5*time.Minute))
	rec = rec.Hold(t0.Add(time.Minute), time.Hour, Entry{Hash: hash})
	if rec.Entries[0].Until == 0 {
		t.Error("a new denial removed the release")
	}
	other := strings.Repeat("cd", 32)
	rec = rec.Hold(t0.Add(3*time.Hour), time.Hour, Entry{Hash: other})
	if len(rec.Entries) != 1 || rec.Entries[0].Hash != other {
		t.Errorf("old entries stayed: %+v", rec.Entries)
	}
	if _, ok := rec.Release(t0.Add(3*time.Hour), time.Hour, hash, t0); ok {
		t.Error("released a call that left the window")
	}
}

func TestParseRefusesWhatWeDidNotWrite(t *testing.T) {
	good, _ := Record{}.Hold(t0, time.Hour, Entry{Hash: hash}).Encode()
	if _, err := Parse(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{}`, `{"version":2,"entries":[]}`, `{"version":1,"entries":[],"x":1}`,
		`{"version":1,"entries":[{"hash":"zz","tool":"a","rule":"b","at":1}]}`,
		`{"version":1,"entries":[]} {}`, `nope`,
	} {
		if _, err := Parse([]byte(bad)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if rec, err := Parse(nil); err != nil || len(rec.Entries) != 0 {
		t.Errorf("no file: %v", err)
	}
}

func TestIDDiffersBetweenSessions(t *testing.T) {
	if ID("a", hash) == ID("b", hash) || len(ID("a", hash)) != 64 {
		t.Error("ids of two sessions must differ")
	}
}
