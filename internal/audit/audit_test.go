package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func openTemp(t *testing.T) (*Log, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "state", "audit.jsonl")
	l, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	return l, p
}

func appendN(t *testing.T, l *Log, n int) {
	t.Helper()
	for i := range n {
		e := Entry{Event: "pre", Tool: "Bash", Verdict: "allow", Rule: "r" + strconv.Itoa(i), InputSHA256: HashInput([]byte{byte(i)})}
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
}

func readLines(t *testing.T, p string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(b), "\n")
	return lines[:len(lines)-1] // the last element is empty after the final newline
}

func writeLines(t *testing.T, p string, lines []string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(strings.Join(lines, "")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustVerify(t *testing.T, p string) Report {
	t.Helper()
	// One file on purpose: the tests of rotation look at each file of the chain.
	r, err := defaults.VerifyFile(sysFS{}, p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAppendAndVerify(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 5)
	r := mustVerify(t, p)
	if !r.OK || r.Entries != 5 || !r.StartsChain || r.Truncated || r.FirstPrev != Genesis || len(r.LastHash) != 64 {
		t.Errorf("report = %+v", r)
	}
}

func TestEntryFields(t *testing.T) {
	l, p := openTemp(t)
	fixed := time.Date(2026, 12, 1, 12, 0, 0, 123456789, time.FixedZone("x", 3600))
	l.deps.Clock = clockFunc(func() time.Time { return fixed })
	in := Entry{
		Version: 99, Time: "forged", Prev: "forged", Hash: "forged",
		Session: "raw-session-id", Event: "pre", Tool: "Bash", Verdict: "ask", Rule: "secret.read",
		Reason: "tainted", InputSHA256: HashInput([]byte("cat ~/.ssh/id_rsa")), Preview: "cat [REDACTED]",
		Host: "claude-code", ZaslonVersion: "0.1.0",
	}
	if err := l.Append(in); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if strings.Contains(string(raw), "raw-session-id") || strings.Contains(string(raw), "forged") {
		t.Fatalf("caller controlled chain fields or raw session leaked: %s", raw)
	}
	var e Entry
	if err := json.Unmarshal(raw, &e); err != nil {
		t.Fatal(err)
	}
	if e.Version != 1 || e.Time != "2026-12-01T11:00:00.123456789Z" || e.Session != HashSession("raw-session-id") || e.Prev != Genesis {
		t.Errorf("entry = %+v", e)
	}
	if e.Verdict != "ask" || e.Rule != "secret.read" || e.Host != "claude-code" || e.Preview != "cat [REDACTED]" {
		t.Errorf("fields lost: %+v", e)
	}
	if len(e.Session) != 32 {
		t.Errorf("session hash length = %d", len(e.Session))
	}
}

func TestAppendRejectsBadInput(t *testing.T) {
	l, _ := openTemp(t)
	tests := []struct {
		name string
		e    Entry
	}{
		{"no event", Entry{Tool: "Bash"}},
		{"raw command as input hash", Entry{Event: "pre", InputSHA256: "rm -rf /"}},
		{"short hash", Entry{Event: "pre", InputSHA256: "abcd"}},
		{"upper case hash", Entry{Event: "pre", InputSHA256: strings.Repeat("A", 64)}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := l.Append(tc.e); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestFieldCaps(t *testing.T) {
	l, p := openTemp(t)
	big := strings.Repeat("ä", 400) + "\xff"
	e := Entry{Event: big, Tool: big, Verdict: big, Rule: big, Reason: big, Host: big, ZaslonVersion: big, Preview: big, Session: big}
	if err := l.Append(e); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	var got Entry
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Preview) > maxPreview || len(got.Tool) > maxField || len(got.Event) > maxField {
		t.Errorf("not capped: preview=%d tool=%d", len(got.Preview), len(got.Tool))
	}
	if !strings.HasSuffix(got.Preview, "ä") {
		t.Errorf("cut inside a rune: %q", got.Preview[len(got.Preview)-3:])
	}
	if r := mustVerify(t, p); !r.OK {
		t.Errorf("report = %+v", r)
	}
}

// TestWorstCaseLine uses control characters, which JSON escapes to six bytes
// each, so every field is as large as it can get. The line must stay under
// maxLine and the tail reader must find it despite its small first window.
func TestWorstCaseLine(t *testing.T) {
	l, p := openTemp(t)
	big := strings.Repeat("\x01", 1000)
	e := Entry{Event: big, Tool: big, Verdict: big, Rule: big, Reason: big, Host: big, ZaslonVersion: big, Preview: big, Session: big}
	appendN(t, l, 1)
	for range 3 {
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	lines := readLines(t, p)
	if n := len(lines[len(lines)-1]); n <= tailWindow || n > maxLine {
		t.Fatalf("line length %d should exceed the first window %d and stay below %d", n, tailWindow, maxLine)
	}
	l2, err := Open(p) // fresh Log without cache must read the long tail
	if err != nil {
		t.Fatal(err)
	}
	if err := l2.Append(Entry{Event: "post"}); err != nil {
		t.Fatal(err)
	}
	if r := mustVerify(t, p); !r.OK || r.Entries != 5 {
		t.Errorf("report = %+v", r)
	}
}

func TestOpenContinuesChain(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 3)
	l2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	appendN(t, l2, 2)
	if r := mustVerify(t, p); !r.OK || r.Entries != 5 {
		t.Errorf("report = %+v", r)
	}
}

func TestTwoLogsSameFileShareChain(t *testing.T) {
	a, p := openTemp(t)
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		appendN(t, a, 1)
		appendN(t, b, 1)
	}
	if r := mustVerify(t, p); !r.OK || r.Entries != 10 {
		t.Errorf("report = %+v", r)
	}
}

func TestOpenErrors(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("empty path must fail")
	}
	t.Run("corrupt tail", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "a.jsonl")
		if err := os.WriteFile(p, []byte("{\"not\":\"an entry\"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v, want ErrCorrupt", err)
		}
		l := newLog(p, defaults, SystemDeps(defaults))
		if err := l.Append(Entry{Event: "x"}); !errors.Is(err, ErrCorrupt) {
			t.Errorf("Append must not extend a damaged chain, err = %v", err)
		}
	})
	t.Run("directory in place of file", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "d")
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p); err == nil {
			t.Error("want error")
		}
	})
	t.Run("parent is a file", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(filepath.Join(f, "audit.jsonl")); err == nil {
			t.Error("want error")
		}
	})
}

func TestPermissionsAndSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits and symlinks")
	}
	t.Run("modes", func(t *testing.T) {
		l, p := openTemp(t)
		appendN(t, l, 1)
		di, _ := os.Stat(filepath.Dir(p))
		fi, _ := os.Stat(p)
		if di.Mode().Perm() != 0o700 || fi.Mode().Perm() != 0o600 {
			t.Errorf("dir %o file %o, want 700 and 600", di.Mode().Perm(), fi.Mode().Perm())
		}
	})
	t.Run("symlinked file", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "target")
		if err := os.WriteFile(target, []byte("precious"), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "audit.jsonl")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(link); err == nil {
			t.Fatal("Open must refuse a symlinked log")
		}
		l := newLog(link, defaults, SystemDeps(defaults))
		if err := l.Append(Entry{Event: "x"}); err == nil {
			t.Fatal("Append must refuse a symlinked log")
		}
		if b, _ := os.ReadFile(target); string(b) != "precious" {
			t.Errorf("target was modified: %q", b)
		}
	})
	t.Run("dangling symlink", func(t *testing.T) {
		base := t.TempDir()
		link := filepath.Join(base, "audit.jsonl")
		if err := os.Symlink(filepath.Join(base, "nowhere"), link); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(link); err == nil {
			t.Fatal("Open must refuse a dangling symlink")
		}
		if _, err := os.Lstat(filepath.Join(base, "nowhere")); err == nil {
			t.Error("the link target was created")
		}
	})
	t.Run("symlinked directory", func(t *testing.T) {
		base := t.TempDir()
		target := filepath.Join(base, "real")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(filepath.Join(link, "audit.jsonl")); err == nil {
			t.Fatal("Open must refuse a symlinked directory")
		}
	})
}

func lookup(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaultPath(t *testing.T) {
	if got, err := DefaultPath(lookup(map[string]string{"ZASLON_AUDIT_FILE": "/x/audit.jsonl"})); err != nil || got != "/x/audit.jsonl" {
		t.Errorf("override: %q, %v", got, err)
	}
	if got, err := DefaultPath(lookup(map[string]string{"ZASLON_STATE_DIR": "/state"})); err != nil || got != filepath.Join("/state", "audit.jsonl") {
		t.Errorf("next to state: %q, %v", got, err)
	}
	if _, err := DefaultPath(lookup(nil)); err == nil {
		t.Error("without any location the path cannot be derived")
	}
}

func TestTamperDetection(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(lines []string) []string
		badLine int
	}{
		{"edit a middle line", func(l []string) []string {
			l[2] = strings.Replace(l[2], `"verdict":"allow"`, `"verdict":"deny"`, 1)
			return l
		}, 3},
		{"delete a middle line", func(l []string) []string { return append(l[:2:2], l[3:]...) }, 3},
		{"reorder two lines", func(l []string) []string { l[1], l[2] = l[2], l[1]; return l }, 2},
		{"duplicate a line", func(l []string) []string { return append(l[:3:3], l[2:]...) }, 4},
		{"edit the last line", func(l []string) []string {
			l[4] = strings.Replace(l[4], `"tool":"Bash"`, `"tool":"Read"`, 1)
			return l
		}, 5},
		{"replace hash with another valid looking one", func(l []string) []string {
			i := strings.Index(l[3], `"hash":"`) + len(`"hash":"`)
			l[3] = l[3][:i] + strings.Repeat("a", 64) + l[3][i+64:]
			return l
		}, 4},
		{"insert whitespace", func(l []string) []string { l[1] = strings.Replace(l[1], `{"v":1,`, `{ "v":1,`, 1); return l }, 2},
		{"insert a garbage line", func(l []string) []string { return append(l[:2:2], append([]string{"garbage\n"}, l[2:]...)...) }, 3},
		{"insert an empty line", func(l []string) []string { return append(l[:2:2], append([]string{"\n"}, l[2:]...)...) }, 3},
		{"unknown field", func(l []string) []string { l[1] = strings.Replace(l[1], `"event"`, `"extra":1,"event"`, 1); return l }, 2},
		{"wrong version", func(l []string) []string { l[1] = strings.Replace(l[1], `"v":1`, `"v":2`, 1); return l }, 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, p := openTemp(t)
			appendN(t, l, 5)
			writeLines(t, p, tc.mutate(readLines(t, p)))
			r := mustVerify(t, p)
			if r.OK || r.BadLine != tc.badLine || r.Problem == "" {
				t.Errorf("report = %+v, want broken at line %d", r, tc.badLine)
			}
		})
	}
}

// TestDeletingTheHeadIsFlagged shows what the file alone can tell: after the
// first lines are removed the chain no longer starts at the genesis value.
func TestDeletingTheHeadIsFlagged(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 4)
	writeLines(t, p, readLines(t, p)[1:])
	r := mustVerify(t, p)
	if !r.OK || r.StartsChain || r.FirstPrev == Genesis || r.Entries != 3 {
		t.Errorf("report = %+v", r)
	}
}

func TestVerifyEdgeCases(t *testing.T) {
	dir := t.TempDir()
	t.Run("empty file", func(t *testing.T) {
		p := filepath.Join(dir, "empty")
		_ = os.WriteFile(p, nil, 0o600)
		if r := mustVerify(t, p); !r.OK || r.Entries != 0 {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if _, err := Verify(filepath.Join(dir, "none")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("only garbage", func(t *testing.T) {
		p := filepath.Join(dir, "garbage")
		_ = os.WriteFile(p, []byte("garbage\n"), 0o600)
		if r := mustVerify(t, p); r.OK || r.BadLine != 1 {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("line too long", func(t *testing.T) {
		p := filepath.Join(dir, "long")
		_ = os.WriteFile(p, bytes.Repeat([]byte("a"), maxLine*2), 0o600)
		if r := mustVerify(t, p); r.OK || r.BadLine != 1 {
			t.Errorf("report = %+v", r)
		}
	})
	t.Run("a directory", func(t *testing.T) {
		if _, err := Verify(dir); err == nil {
			t.Error("want error")
		}
	})
}

func TestTruncatedFinalLine(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 4)
	raw, _ := os.ReadFile(p)
	last := bytes.LastIndexByte(raw[:len(raw)-1], '\n') + 1
	cuts := map[string]int{
		"half a line":         last + (len(raw)-last)/2,
		"one byte":            last + 1,
		"all but the newline": len(raw) - 1,
	}
	for name, cut := range cuts {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(p, raw[:cut], 0o600); err != nil {
				t.Fatal(err)
			}
			r := mustVerify(t, p)
			wantEntries := 3
			if cut == len(raw)-1 {
				wantEntries = 4 // the line is whole, only the newline is missing
			}
			if !r.OK || !r.Truncated || r.Entries != wantEntries {
				t.Errorf("report = %+v, want ok, truncated, %d entries", r, wantEntries)
			}
		})
	}
}

// TestAppendHealsTornTail is the crash safety test: a process died in the middle
// of its write. The next append must drop the fragment and keep one valid chain.
func TestAppendHealsTornTail(t *testing.T) {
	cases := map[string]func(raw []byte, last int) []byte{
		"fragment": func(raw []byte, last int) []byte { return raw[:last+20] },
		"missing newline only": func(raw []byte, last int) []byte {
			return raw[:len(raw)-1]
		},
		"torn first line": func(raw []byte, _ int) []byte { return raw[:30] },
	}
	for name, cut := range cases {
		t.Run(name, func(t *testing.T) {
			l, p := openTemp(t)
			appendN(t, l, 3)
			raw, _ := os.ReadFile(p)
			last := bytes.LastIndexByte(raw[:len(raw)-1], '\n') + 1
			if err := os.WriteFile(p, cut(raw, last), 0o600); err != nil {
				t.Fatal(err)
			}
			fresh, err := Open(p) // a new process
			if err != nil {
				t.Fatal(err)
			}
			appendN(t, fresh, 2)
			r := mustVerify(t, p)
			if !r.OK || r.Truncated || r.BadLine != 0 || r.Entries < 2 {
				t.Errorf("report = %+v", r)
			}
		})
	}
}

func TestReadHeadLimits(t *testing.T) {
	t.Run("huge final fragment", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "a")
		_ = os.WriteFile(p, bytes.Repeat([]byte("a"), maxLine*3), 0o600)
		if _, err := Open(p); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("huge complete line", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "a")
		_ = os.WriteFile(p, append(bytes.Repeat([]byte("a"), maxLine*3), '\n'), 0o600)
		if _, err := Open(p); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("only a newline", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "a")
		_ = os.WriteFile(p, []byte("\n"), 0o600)
		if _, err := Open(p); !errors.Is(err, ErrCorrupt) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestConcurrentGoroutines(t *testing.T) {
	l, p := openTemp(t)
	other, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		lg := l
		if i%2 == 1 {
			lg = other // separate Log values only share the file lock
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 10 {
				if err := lg.Append(Entry{Event: "pre", Rule: fmt.Sprintf("%d-%d", i, j)}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if r := mustVerify(t, p); !r.OK || r.Entries != 200 {
		t.Errorf("report = %+v", r)
	}
}

const (
	helperEnv = "ZASLON_AUDIT_HELPER_FILE"
	helperID  = "ZASLON_AUDIT_HELPER_ID"
)

// TestHelperProcess is not a test. The multi-process test re-executes the test
// binary with helperEnv set, which turns it into one hook process that opens
// the log on its own and appends 50 entries.
func TestHelperProcess(t *testing.T) {
	p := os.Getenv(helperEnv)
	if p == "" {
		t.Skip("helper only")
	}
	l, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		if err := l.Append(Entry{Event: "pre", Rule: os.Getenv(helperID) + "-" + strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConcurrentProcesses(t *testing.T) {
	_, p := openTemp(t)
	const procs, each = 8, 50
	var wg sync.WaitGroup
	for i := range procs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperProcess$")
			cmd.Env = append(os.Environ(), helperEnv+"="+p, helperID+"="+strconv.Itoa(i))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("helper %d: %v\n%s", i, err, out)
			}
		}()
	}
	wg.Wait()
	r := mustVerify(t, p)
	if !r.OK || r.Entries != procs*each || !r.StartsChain {
		t.Fatalf("report = %+v, want %d valid entries", r, procs*each)
	}
}

func TestRotate(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 5)
	before := mustVerify(t, p)

	if err := Rotate(p, 1<<20); err != nil {
		t.Fatal(err)
	}
	if r := mustVerify(t, p); r.Entries != 5 {
		t.Fatalf("under the limit must not rotate: %+v", r)
	}
	if err := Rotate(p, 100); err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(p + ".2*")
	if len(matches) != 1 {
		t.Fatalf("rotated files = %v", matches)
	}
	old := mustVerify(t, matches[0])
	if !old.OK || old.Entries != 5 || old.LastHash != before.LastHash {
		t.Errorf("rotated file changed: %+v", old)
	}
	fresh := mustVerify(t, p)
	if !fresh.OK || fresh.Entries != 1 || fresh.FirstPrev != old.LastHash || fresh.StartsChain {
		t.Errorf("new file must chain to the old one: %+v", fresh)
	}
	if _, err := os.Stat(p + ".new"); err == nil {
		t.Error("temp file left behind")
	}
	// The old Log value keeps working across the switch and extends the new file.
	appendN(t, l, 3)
	if r := mustVerify(t, p); !r.OK || r.Entries != 4 || r.FirstPrev != old.LastHash {
		t.Errorf("report = %+v", r)
	}
	fi, _ := os.Stat(p)
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("rotated log mode %o", fi.Mode().Perm())
	}
}

func TestRotateSameSecondAndErrors(t *testing.T) {
	l, p := openTemp(t)
	for range 3 {
		appendN(t, l, 2)
		if err := Rotate(p, 10); err != nil {
			t.Fatal(err)
		}
	}
	matches, _ := filepath.Glob(p + ".2*")
	if len(matches) != 3 {
		t.Errorf("rotated files = %v, want 3 distinct names", matches)
	}
	if err := Rotate(p, 0); err == nil {
		t.Error("non-positive size must fail")
	}
	if err := Rotate(filepath.Join(t.TempDir(), "missing"), 10); err != nil {
		t.Errorf("missing log is nothing to rotate: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad")
	_ = os.WriteFile(bad, []byte("garbage that is long enough\n"), 0o600)
	if err := Rotate(bad, 5); !errors.Is(err, ErrCorrupt) {
		t.Errorf("a damaged log must not be rotated silently: %v", err)
	}
}

func TestLockTimeout(t *testing.T) {
	cfg := defaults
	cfg.Locks.Wait = 30 * time.Millisecond
	p := filepath.Join(t.TempDir(), "state", "audit.jsonl")
	l, err := New(p, cfg, SystemDeps(cfg))
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := SystemDeps(cfg).Locker.Lock(p + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := l.Append(Entry{Event: "x"}); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Append must report a held lock, got %v", err)
	}
	if err := l.Rotate(1); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Rotate must report a held lock, got %v", err)
	}
	if _, err := New(p, cfg, SystemDeps(cfg)); !errors.Is(err, ErrLockTimeout) {
		t.Errorf("Open must report a held lock, got %v", err)
	}
}

func TestHashHelpers(t *testing.T) {
	if got := HashInput([]byte("abc")); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("HashInput = %s", got)
	}
	if HashSession("a") == HashSession("b") || HashSession("a") != HashSession(strings.ToLower("A")) {
		t.Error("HashSession must be stable and distinct")
	}
}

func BenchmarkAppend(b *testing.B) {
	l, err := Open(filepath.Join(b.TempDir(), "audit.jsonl"))
	if err != nil {
		b.Fatal(err)
	}
	e := Entry{Event: "pre", Tool: "Bash", Verdict: "allow", Rule: "net.egress", InputSHA256: HashInput([]byte("ls")), Host: "claude-code", ZaslonVersion: "0.1.0", Session: "s"}
	b.ResetTimer()
	for range b.N {
		if err := l.Append(e); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkAppendColdProcess approximates a hook process: a fresh Log without
// cache for every entry, so the tail is read and parsed each time.
func BenchmarkAppendColdProcess(b *testing.B) {
	p := filepath.Join(b.TempDir(), "audit.jsonl")
	e := Entry{Event: "pre", Tool: "Bash", Verdict: "allow", InputSHA256: HashInput([]byte("ls")), Session: "s"}
	b.ResetTimer()
	for range b.N {
		l, err := Open(p)
		if err != nil {
			b.Fatal(err)
		}
		if err := l.Append(e); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerify(b *testing.B) {
	p := filepath.Join(b.TempDir(), "audit.jsonl")
	l, err := Open(p)
	if err != nil {
		b.Fatal(err)
	}
	for range 1000 {
		if err := l.Append(Entry{Event: "pre", Tool: "Bash", Verdict: "allow"}); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for range b.N {
		if r, err := Verify(p); err != nil || !r.OK {
			b.Fatal(err)
		}
	}
}

func TestRotateReplacesStaleTempFile(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 3)
	if err := os.WriteFile(p+".new", []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Rotate(p, 10); err != nil {
		t.Fatal(err)
	}
	if r := mustVerify(t, p); !r.OK || r.Entries != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestRotateFailsWhenNewFileCannotBeCreated(t *testing.T) {
	l, p := openTemp(t)
	appendN(t, l, 3)
	// A non-empty directory cannot be removed, so creating the new log fails.
	if err := os.MkdirAll(filepath.Join(p+".new", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Rotate(p, 10); err == nil {
		t.Fatal("want error")
	}
	if r := mustVerify(t, p); !r.OK || r.Entries != 3 {
		t.Errorf("the old log must stay intact: %+v", r)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		{"abc", 5, "abc"},
		{"abcdef", 3, "abc"},
		{"aä", 2, "a"},
		{"\xff", 5, "�"},
	}
	for _, tc := range tests {
		if got := truncate(tc.in, tc.n); got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}
