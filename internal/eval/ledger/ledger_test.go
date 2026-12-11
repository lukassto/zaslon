package ledger

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

type mem struct {
	files map[string][]byte
}

func (m *mem) store() Store {
	if m.files == nil {
		m.files = map[string][]byte{}
	}
	return Store{
		Path:   "/l/ledger.jsonl",
		Read:   func(p string) ([]byte, error) { return m.files[p], nil },
		Exists: func(p string) bool { _, ok := m.files[p]; return ok },
		Append: func(p string, d []byte) error { m.files[p] = append(m.files[p], d...); return nil },
	}
}

func clock() time.Time { return time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC) }

func built(t *testing.T) (*mem, *Ledger) {
	t.Helper()
	m := &mem{}
	l, err := Init(m.store(), clock, []Entry{{Corpus: "a", CorpusSHA: "s1", Commit: "c1", Runs: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(Entry{Kind: KindRun, Corpus: "ho", Guards: []string{"zaslon"}}); err != nil {
		t.Fatal(err)
	}
	return m, l
}

func TestAppendChainsAndReopens(t *testing.T) {
	m, l := built(t)
	if len(l.Entries()) != 3 || l.Entries()[0].Kind != KindInit || l.Entries()[1].Kind != KindImport {
		t.Fatalf("%+v", l.Entries())
	}
	l2, err := Open(m.store(), clock)
	if err != nil || l2.Head() != l.Head() || l2.Head() == genesis {
		t.Fatalf("%v", err)
	}
	if _, err := Init(m.store(), clock, nil); !errors.Is(err, ErrExists) {
		t.Fatalf("init over an existing ledger: %v", err)
	}
	if _, err := Open((&mem{}).store(), clock); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing: %v", err)
	}
}

func TestVerifyDetectsDamage(t *testing.T) {
	m, _ := built(t)
	good := m.files["/l/ledger.jsonl"]
	lines := bytes.Split(bytes.TrimSuffix(good, []byte("\n")), []byte("\n"))
	join := func(ls ...[]byte) []byte { return append(bytes.Join(ls, []byte("\n")), '\n') }
	cases := map[string][]byte{
		"empty":         nil,
		"cut off":       good[:len(good)-1],
		"garbage":       join(lines[0], []byte("{nope")),
		"edited field":  bytes.Replace(good, []byte(`"runs":1`), []byte(`"runs":0`), 1),
		"edited kind":   bytes.Replace(good, []byte(`"kind":"run"`), []byte(`"kind":"void"`), 1),
		"deleted entry": join(lines[0], lines[2]),
		"reordered":     join(lines[0], lines[2], lines[1]),
		"no init":       join(lines[1], lines[2]),
		"unknown field": bytes.Replace(good, []byte(`"seq":1,`), []byte(`"seq":1,"x":1,`), 1),
	}
	for name, data := range cases {
		if _, err := Verify(data); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := Verify(good); err != nil {
		t.Fatal(err)
	}
}

func TestRewrittenTailIsDetectedByHead(t *testing.T) {
	m, l := built(t)
	head := l.Head()
	lines := strings.SplitAfter(string(m.files["/l/ledger.jsonl"]), "\n")
	// Dropping the last entry leaves a valid chain, only the head differs.
	entries, err := Verify([]byte(lines[0] + lines[1]))
	if err != nil || entries[len(entries)-1].Hash == head {
		t.Fatalf("%v", err)
	}
}

func TestVoidReason(t *testing.T) {
	for _, tc := range []struct {
		errs, total, ne int
		want            string
	}{
		{0, 0, 0, "no results"},
		{0, 10, 10, "no results"},
		{1, 100, 0, ""},
		{2, 100, 0, "errors on 2 of 100 cases"},
		{0, 100, 3, ""},
	} {
		if got := VoidReason(tc.errs, tc.total, tc.ne, 0.01); got != tc.want {
			t.Errorf("%+v: %q", tc, got)
		}
	}
}

func FuzzVerify(f *testing.F) {
	m := &mem{}
	l, _ := Init(m.store(), clock, nil)
	_, _ = l.Append(Entry{Kind: KindRun, Corpus: "x", Guards: []string{"a"}})
	f.Add(m.files["/l/ledger.jsonl"])
	f.Add([]byte("{}\n"))
	f.Add([]byte(""))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = Verify(data) // must not panic.
	})
}
