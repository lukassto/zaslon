package audit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func addLines(t *testing.T, path string, n int) {
	t.Helper()
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		if err := l.Append(Entry{Event: "pre", Tool: "Bash", Verdict: "ask", ToolUse: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanFromContinuesWhereItStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	addLines(t, path, 3)
	var first []string
	pos, err := ScanFrom(path, Resume{}, func(e Entry) { first = append(first, e.ToolUse) })
	if err != nil || len(first) != 3 {
		t.Fatalf("first: %v %v", first, err)
	}
	if again, err := ScanFrom(path, pos, func(Entry) { t.Error("an entry was read twice") }); err != nil || again != pos {
		t.Fatalf("nothing new: %+v %v", again, err)
	}
	addLines(t, path, 2)
	var next []string
	pos2, err := ScanFrom(path, pos, func(e Entry) { next = append(next, e.ToolUse) })
	if err != nil || len(next) != 2 || pos2.Offset <= pos.Offset || pos2.LastHash == pos.LastHash {
		t.Fatalf("next: %v %+v %v", next, pos2, err)
	}
}

func TestScanFromRefusesALogThatDoesNotContinue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	addLines(t, path, 3)
	pos, err := ScanFrom(path, Resume{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Shorter log.
	other := filepath.Join(dir, "other.jsonl")
	addLines(t, other, 1)
	if _, err := ScanFrom(other, pos, nil); !errors.Is(err, ErrDiverged) {
		t.Errorf("shorter log: %v", err)
	}
	// Same length, other content: a log of the same size cannot continue the hash.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	addLines(t, path, 4)
	// The saved offset may fall inside a line or on a line that does not continue the hash: either way it is an error.
	if _, err := ScanFrom(path, pos, nil); err == nil {
		t.Errorf("replaced log: no error")
	}
}

func TestScanFromLeavesAnUnfinishedLineAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	addLines(t, path, 2)
	whole, err := ScanFrom(path, Resume{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"v":1,"time":"x`); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	pos, err := ScanFrom(path, Resume{}, nil)
	if err != nil || pos != whole {
		t.Errorf("a half written line moved the position: %+v %v", pos, err)
	}
}

func TestScanFromRejectsADamagedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	addLines(t, path, 2)
	data, _ := os.ReadFile(path)
	data[20] ^= 1
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanFrom(path, Resume{}, nil); err == nil {
		t.Error("a damaged line was accepted")
	}
}

func TestScanLooseReadsWhatDecodes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	addLines(t, path, 3)
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("not json\n")
	_ = f.Close()
	n := 0
	if err := ScanLoose(path, func(Entry) { n++ }); err != nil || n != 3 {
		t.Errorf("n = %d, err = %v", n, err)
	}
	if err := ScanLoose(filepath.Join(t.TempDir(), "none"), nil); err == nil {
		t.Error("a missing log is an error")
	}
}

func TestConfirmedByIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Entry{Event: "learn_apply", ConfirmedBy: "ui", Approval: "x"}); err != nil {
		t.Fatal(err)
	}
	var got Entry
	if _, err := Scan(path, func(e Entry) { got = e }); err != nil || got.ConfirmedBy != "ui" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func FuzzScanFrom(f *testing.F) {
	for _, seed := range []string{"", "{}\n", `{"v":1}` + "\n", "\x00\xff\n", `{"v":1,"time":"x","event":"pre","prev":"` + string(make([]byte, 0)) + `"}`} {
		f.Add([]byte(seed), int64(0))
	}
	f.Fuzz(func(t *testing.T, data []byte, offset int64) {
		path := filepath.Join(t.TempDir(), "audit.jsonl")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if offset < 0 {
			offset = -offset
		}
		pos, err := ScanFrom(path, Resume{Offset: offset % (int64(len(data)) + 2), LastHash: "x"}, func(Entry) {})
		if err == nil && pos.Offset > int64(len(data)) {
			t.Fatalf("position %d past the end %d", pos.Offset, len(data))
		}
	})
}
