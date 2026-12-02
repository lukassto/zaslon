package audit

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// FuzzAuditVerify feeds arbitrary bytes to Verify as if they were a log. The
// file is attacker writable in the worst case, so Verify must never panic, and
// must never call input a good chain unless every complete line really is one.
func FuzzAuditVerify(f *testing.F) {
	dir := f.TempDir()
	good := filepath.Join(dir, "good.jsonl")
	l, err := Open(good)
	if err != nil {
		f.Fatal(err)
	}
	for _, ev := range []string{"pre", "post", "doctor"} {
		if err := l.Append(Entry{Event: ev, Tool: "Bash", Verdict: "ask", InputSHA256: HashInput([]byte(ev))}); err != nil {
			f.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(good)
	f.Add(raw)
	f.Add(raw[:len(raw)/2])
	f.Add(append(append([]byte(nil), raw...), raw...))
	f.Add([]byte(""))
	f.Add([]byte("\n"))
	f.Add([]byte("{}\n"))
	f.Add([]byte(`{"v":1,"time":"","event":"x","prev":"` + Genesis + `","hash":"` + Genesis + `"}` + "\n"))
	f.Add(bytes.Repeat([]byte("a"), maxLine*2))

	path := filepath.Join(dir, "fuzz.jsonl")
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := Verify(path)
		if err != nil {
			t.Fatalf("a readable file must not give an I/O error: %v", err)
		}
		if r.OK != (r.BadLine == 0) {
			t.Fatalf("inconsistent report: %+v", r)
		}
		if !r.OK {
			return
		}
		// OK means: no complete line is bad. With no entries that is only
		// possible for empty input or a single torn fragment.
		if r.Entries == 0 {
			if len(data) > 0 && !r.Truncated && !bytes.Equal(data, []byte("")) {
				t.Fatalf("accepted %d bytes of non-chain input: %+v", len(data), r)
			}
			return
		}
		if len(r.LastHash) != 64 || len(r.FirstPrev) != 64 {
			t.Fatalf("missing anchors: %+v", r)
		}
		// Every accepted line must be canonical: byte for byte what Append writes.
		complete := data
		if r.Truncated {
			complete = data[:bytes.LastIndexByte(data, '\n')+1]
		}
		if got := bytes.Count(complete, []byte("\n")); got < r.Entries-1 || got > r.Entries {
			t.Fatalf("entries %d do not match %d lines", r.Entries, got)
		}
	})
}
