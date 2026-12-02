package taint

import (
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

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTierString(t *testing.T) {
	tests := []struct {
		tier Tier
		want string
	}{
		{TierTrusted, "trusted"},
		{TierSemi, "semi"},
		{TierUntrusted, "untrusted"},
		{Tier(9), "tier(9)"},
	}
	for _, tc := range tests {
		if got := tc.tier.String(); got != tc.want {
			t.Errorf("Tier(%d).String() = %q, want %q", int(tc.tier), got, tc.want)
		}
	}
}

func lookup(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDefaultDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	home := t.TempDir()
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"override", map[string]string{"ZASLON_STATE_DIR": "/x/y"}, "/x/y"},
		{"xdg", map[string]string{"XDG_STATE_HOME": "/xdg"}, filepath.Join("/xdg", "zaslon")},
		{"relative xdg ignored", map[string]string{"XDG_STATE_HOME": "rel"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"HOME": home, "USERPROFILE": home}
			for k, v := range tc.env {
				env[k] = v
			}
			got, err := DefaultDir(lookup(env))
			if err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if tc.want == "" && !strings.HasPrefix(got, home) {
				t.Errorf("got %q, want a path under %q", got, home)
			}
		})
	}
}

func TestDefaultDirPlatformFallback(t *testing.T) {
	home := t.TempDir()
	got, err := DefaultDir(lookup(map[string]string{"HOME": home, "USERPROFILE": home}))
	if err != nil {
		t.Fatal(err)
	}
	var want string
	switch runtime.GOOS {
	case "darwin":
		want = filepath.Join(home, "Library", "Application Support", "zaslon", "state")
	case "windows":
		t.Skip("depends on LOCALAPPDATA")
	default:
		want = filepath.Join(home, ".local", "state", "zaslon")
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOpen(t *testing.T) {
	t.Run("creates private dir", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("unix permission bits")
		}
		dir := filepath.Join(t.TempDir(), "a", "b")
		if _, err := Open(dir); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != 0o700 {
			t.Errorf("mode = %o, want 700", got)
		}
	})
	t.Run("reopen existing", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "s")
		for range 2 {
			if _, err := Open(dir); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("empty", func(t *testing.T) {
		if _, err := Open(""); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run("file instead of dir", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(p); !errors.Is(err, ErrUnsafeDir) {
			t.Fatalf("err = %v, want ErrUnsafeDir", err)
		}
	})
	t.Run("symlink", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symlinks need privileges")
		}
		base := t.TempDir()
		target := filepath.Join(base, "real")
		if err := os.Mkdir(target, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(base, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(link); !errors.Is(err, ErrUnsafeDir) {
			t.Fatalf("err = %v, want ErrUnsafeDir", err)
		}
	})
	t.Run("world writable", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("unix permission bits")
		}
		dir := filepath.Join(t.TempDir(), "w")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(dir); !errors.Is(err, ErrUnsafeDir) {
			t.Fatalf("err = %v, want ErrUnsafeDir", err)
		}
	})
}

func TestSessionPathIsSafe(t *testing.T) {
	s := newStore(t)
	hostile := []string{"", "../../etc/passwd", "a/b", `a\b`, "x\x00y", strings.Repeat("A", 1<<16), "..", "."}
	seen := map[string]string{}
	for _, id := range hostile {
		p := s.path(id)
		if filepath.Dir(p) != s.dir {
			t.Errorf("id %.20q escapes the directory: %s", id, p)
		}
		if !s.isSessionFile(filepath.Base(p)) {
			t.Errorf("id %.20q gave unexpected name %s", id, filepath.Base(p))
		}
		if other, dup := seen[p]; dup {
			t.Errorf("ids %q and %q share %s", other, id, p)
		}
		seen[p] = id
	}
}

func TestMarkGet(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		marks    []Source
		wantTier Tier
		wantN    int
		tainted  bool
	}{
		{"none", nil, TierTrusted, 0, false},
		{"trusted ignored", []Source{{Kind: "x", Ref: "y", Tier: TierTrusted}}, TierTrusted, 0, false},
		{"one", []Source{{Kind: "web", Ref: "WebFetch", Tier: TierUntrusted}}, TierUntrusted, 1, true},
		{"semi only", []Source{{Kind: "file", Ref: "o", Tier: TierSemi}}, TierSemi, 1, true},
		{"idempotent", []Source{
			{Kind: "web", Ref: "a", Tier: TierUntrusted, At: at}, {Kind: "web", Ref: "a", Tier: TierUntrusted},
		}, TierUntrusted, 1, true},
		{"tier raised", []Source{
			{Kind: "k", Ref: "r", Tier: TierSemi}, {Kind: "k", Ref: "r", Tier: TierUntrusted},
		}, TierUntrusted, 1, true},
		{"tier never lowered", []Source{
			{Kind: "k", Ref: "r", Tier: TierUntrusted}, {Kind: "k", Ref: "r", Tier: TierSemi},
		}, TierUntrusted, 1, true},
		{"distinct refs", []Source{
			{Kind: "k", Ref: "a", Tier: TierSemi}, {Kind: "k", Ref: "b", Tier: TierSemi}, {Kind: "j", Ref: "a", Tier: TierSemi},
		}, TierSemi, 3, true},
		{"out of range tier is worst", []Source{{Kind: "k", Ref: "r", Tier: Tier(77)}}, TierUntrusted, 1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			for _, m := range tc.marks {
				if err := s.Mark("sess", m); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.Get("sess")
			if err != nil {
				t.Fatal(err)
			}
			if got.Tainted != tc.tainted || got.Tier != tc.wantTier || len(got.Sources) != tc.wantN {
				t.Errorf("got %+v, want tainted=%v tier=%v n=%d", got, tc.tainted, tc.wantTier, tc.wantN)
			}
			other, err := s.Get("other")
			if err != nil || other.Tainted {
				t.Errorf("another session must stay clean, got %+v, %v", other, err)
			}
		})
	}
}

func TestMarkRejectsEmptyKind(t *testing.T) {
	if err := newStore(t).Mark("s", Source{Ref: "r", Tier: TierSemi}); err == nil {
		t.Fatal("want error")
	}
}

func TestMarkKeepsFirstSeenTime(t *testing.T) {
	s := newStore(t)
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.deps.Clock = clockFunc(func() time.Time { return t1 })
	src := Source{Kind: "web", Ref: "h", Tier: TierUntrusted}
	if err := s.Mark("s", src); err != nil {
		t.Fatal(err)
	}
	s.deps.Clock = clockFunc(func() time.Time { return t1.Add(time.Hour) })
	if err := s.Mark("s", src); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Get("s")
	if len(st.Sources) != 1 || !st.Sources[0].At.Equal(t1) {
		t.Errorf("sources = %+v, want first seen %v", st.Sources, t1)
	}
}

func TestMarkTruncatesLabels(t *testing.T) {
	s := newStore(t)
	long := strings.Repeat("ä", 500) + "\xff"
	if err := s.Mark("s", Source{Kind: long, Ref: long, Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("s")
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sources[0].Kind) > maxKind || len(st.Sources[0].Ref) > maxRef {
		t.Errorf("labels not capped: %d %d", len(st.Sources[0].Kind), len(st.Sources[0].Ref))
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
		{"", 0, ""},
	}
	for _, tc := range tests {
		if got := truncate(tc.in, tc.n); got != tc.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
		}
	}
}

func TestSourceCap(t *testing.T) {
	s := newStore(t)
	for i := range maxSources + 10 {
		if err := s.Mark("s", Source{Kind: "k", Ref: strconv.Itoa(i), Tier: TierSemi}); err != nil {
			t.Fatal(err)
		}
	}
	st, _ := s.Get("s")
	if len(st.Sources) != maxSources {
		t.Fatalf("len = %d, want %d", len(st.Sources), maxSources)
	}
	// A source of equal rank does not displace anything.
	if st.Sources[maxSources-1].Ref != strconv.Itoa(maxSources-1) {
		t.Errorf("equal tier source evicted an entry: last = %s", st.Sources[maxSources-1].Ref)
	}
	// A higher tier source does, and the tier is kept.
	if err := s.Mark("s", Source{Kind: "web", Ref: "evil", Tier: TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	st, _ = s.Get("s")
	last := st.Sources[len(st.Sources)-1]
	if len(st.Sources) != maxSources || last.Ref != "evil" || st.Tier != TierUntrusted {
		t.Errorf("got len=%d last=%+v tier=%v", len(st.Sources), last, st.Tier)
	}
	if st.Sources[0].Ref != "1" {
		t.Errorf("oldest low tier entry should be evicted, first = %s", st.Sources[0].Ref)
	}
}

func TestGetFailsClosed(t *testing.T) {
	tests := []struct {
		name    string
		content string
		raw     []byte
	}{
		{"not json", "garbage", nil},
		{"empty", "", nil},
		{"null", "null", nil},
		{"wrong version", `{"v":2,"tainted":false,"tier":0,"sources":[]}`, nil},
		{"no version", `{"tainted":false}`, nil},
		{"tier out of range", `{"v":1,"tainted":true,"tier":9,"sources":[]}`, nil},
		{"negative tier", `{"v":1,"tainted":true,"tier":-1,"sources":[]}`, nil},
		{"source tier out of range", `{"v":1,"tainted":true,"tier":2,"sources":[{"kind":"a","ref":"b","tier":5}]}`, nil},
		{"clean but has tier", `{"v":1,"tainted":false,"tier":2,"sources":[]}`, nil},
		{"clean but has sources", `{"v":1,"tainted":false,"tier":0,"sources":[{"kind":"a","ref":"b","tier":1}]}`, nil},
		{"trailing data", `{"v":1,"tainted":true,"tier":1,"sources":[]} x`, nil},
		{"too many sources", `{"v":1,"tainted":true,"tier":1,"sources":[` + strings.Repeat(`{"kind":"a","ref":"b","tier":1},`, maxSources) + `{"kind":"a","ref":"b","tier":1}]}`, nil},
		{"oversized", strings.Repeat(" ", maxFileSize+1), nil},
		{"bad time", `{"v":1,"tainted":true,"tier":1,"sources":[{"kind":"a","ref":"b","tier":1,"at":"yesterday"}]}`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			if err := os.WriteFile(s.path("s"), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			st, err := s.Get("s")
			if !errors.Is(err, ErrCorrupt) {
				t.Fatalf("err = %v, want ErrCorrupt", err)
			}
			if !st.Tainted || st.Tier != TierUntrusted {
				t.Errorf("state = %+v, want tainted untrusted", st)
			}
		})
	}
}

func TestGetIgnoresUnknownFields(t *testing.T) {
	s := newStore(t)
	content := `{"v":1,"tainted":true,"tier":1,"future":{"a":1},"sources":[{"kind":"file","ref":"o","tier":1,"extra":true}]}`
	if err := os.WriteFile(s.path("s"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("s")
	if err != nil || !st.Tainted || st.Tier != TierSemi || len(st.Sources) != 1 {
		t.Errorf("got %+v, %v", st, err)
	}
}

func TestGetNotRegularFile(t *testing.T) {
	s := newStore(t)
	if err := os.Mkdir(s.path("s"), 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("s")
	if !errors.Is(err, ErrCorrupt) || !st.Tainted {
		t.Errorf("got %+v, %v", st, err)
	}
}

func TestGetUnreadableFailsClosed(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix permissions and a non-root user")
	}
	s := newStore(t)
	if err := s.Mark("s", Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.path("s"), 0); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("s")
	if err == nil || !st.Tainted || st.Tier != TierUntrusted {
		t.Errorf("got %+v, %v", st, err)
	}
	if err := s.Mark("s", Source{Kind: "k", Ref: "r2", Tier: TierSemi}); err == nil {
		t.Error("Mark on an unreadable file must fail instead of overwriting")
	}
}

func TestMarkOnCorruptKeepsWorstTier(t *testing.T) {
	s := newStore(t)
	if err := os.WriteFile(s.path("s"), []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Mark("s", Source{Kind: "file", Ref: "o", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("s")
	if err != nil {
		t.Fatalf("file should be healed: %v", err)
	}
	if st.Tier != TierUntrusted || len(st.Sources) != 1 {
		t.Errorf("got %+v, want untrusted with one source", st)
	}
}

func TestClear(t *testing.T) {
	s := newStore(t)
	if err := s.Clear("none"); err != nil {
		t.Fatalf("clearing a missing state: %v", err)
	}
	if err := s.Mark("s", Source{Kind: "web", Ref: "w", Tier: TierUntrusted}); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear("s"); err != nil {
		t.Fatal(err)
	}
	if st, err := s.Get("s"); err != nil || st.Tainted {
		t.Errorf("got %+v, %v", st, err)
	}
}

func TestClearErrorWhenNotRemovable(t *testing.T) {
	s := newStore(t)
	p := s.path("s")
	if err := os.Mkdir(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear("s"); err == nil {
		t.Fatal("want error for a non-empty directory")
	}
}

func TestPrune(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"old", "new", "old2"} {
		if err := s.Mark(id, Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-48 * time.Hour)
	for _, id := range []string{"old", "old2"} {
		if err := os.Chtimes(s.path(id), past, past); err != nil {
			t.Fatal(err)
		}
	}
	staleTmp := filepath.Join(s.dir, tmpPrefix+"crashed")
	foreign := filepath.Join(s.dir, "audit.jsonl")
	for _, p := range []string{staleTmp, foreign} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.Prune(24 * time.Hour)
	if err != nil || n != 2 {
		t.Fatalf("Prune = %d, %v, want 2", n, err)
	}
	if _, err := os.Stat(staleTmp); !errors.Is(err, os.ErrNotExist) {
		t.Error("stale temp file should be gone")
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Error("files that are not session state must be left alone")
	}
	if st, _ := s.Get("new"); !st.Tainted {
		t.Error("recent session must survive")
	}
	if _, err := s.Prune(-time.Second); err == nil {
		t.Error("negative age must fail")
	}
}

func TestMarkRefreshesAgeWithoutRewrite(t *testing.T) {
	s := newStore(t)
	src := Source{Kind: "k", Ref: "r", Tier: TierSemi}
	if err := s.Mark("s", src); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(s.path("s"), past, past); err != nil {
		t.Fatal(err)
	}
	if err := s.Mark("s", src); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Prune(time.Hour); err != nil || n != 0 {
		t.Errorf("an active session was pruned: %d, %v", n, err)
	}
}

func TestConcurrentGoroutines(t *testing.T) {
	s := newStore(t)
	const n = 32
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Mark("s", Source{Kind: "k", Ref: strconv.Itoa(i), Tier: TierSemi}); err != nil {
				t.Error(err)
			}
			if _, err := s.Get("s"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	st, err := s.Get("s")
	if err != nil || len(st.Sources) != n {
		t.Fatalf("got %d sources, %v, want %d", len(st.Sources), err, n)
	}
}

const (
	helperEnv  = "ZASLON_TAINT_HELPER_DIR"
	helperProc = "ZASLON_TAINT_HELPER_ID"
	perProc    = 7 // 8 processes times 7 stay below the 64 source cap
)

// TestHelperProcess is not a test. The multi-process test re-executes the test
// binary with helperEnv set, which makes it act as one hook process.
func TestHelperProcess(t *testing.T) {
	dir := os.Getenv(helperEnv)
	if dir == "" {
		t.Skip("helper only")
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	id := os.Getenv(helperProc)
	for i := range perProc {
		if err := s.Mark("shared", Source{Kind: "k", Ref: fmt.Sprintf("p%s-%d", id, i), Tier: TierSemi}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConcurrentProcesses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	const procs = 8
	var wg sync.WaitGroup
	for i := range procs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperProcess$")
			cmd.Env = append(os.Environ(), helperEnv+"="+dir, helperProc+"="+strconv.Itoa(i))
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("helper %d: %v\n%s", i, err, out)
			}
		}()
	}
	wg.Wait()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.Get("shared")
	if err != nil || len(st.Sources) != procs*perProc {
		t.Fatalf("got %d sources, %v, want %d", len(st.Sources), err, procs*perProc)
	}
}

func TestNoTempFilesLeftBehind(t *testing.T) {
	s := newStore(t)
	for i := range 5 {
		if err := s.Mark("s", Source{Kind: "k", Ref: strconv.Itoa(i), Tier: TierSemi}); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(s.dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpPrefix) {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestWriteFailureCleansUp(t *testing.T) {
	s := newStore(t)
	// A directory in the target's place makes the rename fail after the temp file exists.
	if err := os.Mkdir(s.path("s"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.path("s"), "x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.Mark("s", Source{Kind: "k", Ref: "r", Tier: TierSemi})
	if err == nil {
		t.Fatal("want error")
	}
	entries, _ := os.ReadDir(s.dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tmpPrefix) {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestStateFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits")
	}
	s := newStore(t)
	if err := s.Mark("s", Source{Kind: "k", Ref: "r", Tier: TierSemi}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(s.path("s"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("mode = %o, want 600", got)
	}
}

func BenchmarkGet(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "s"))
	if err != nil {
		b.Fatal(err)
	}
	if err := s.Mark("s", Source{Kind: "web", Ref: "WebFetch", Tier: TierUntrusted}); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := s.Get("s"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetMissing(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "s"))
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if _, err := s.Get("none"); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMarkIdempotent is the common case: the same source seen again.
func BenchmarkMarkIdempotent(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "s"))
	if err != nil {
		b.Fatal(err)
	}
	src := Source{Kind: "web", Ref: "WebFetch", Tier: TierUntrusted}
	if err := s.Mark("s", src); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if err := s.Mark("s", src); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMarkNew writes a new state file each time (temp file, fsync, rename).
func BenchmarkMarkNew(b *testing.B) {
	s, err := Open(filepath.Join(b.TempDir(), "s"))
	if err != nil {
		b.Fatal(err)
	}
	src := Source{Kind: "web", Ref: "WebFetch", Tier: TierUntrusted}
	b.ResetTimer()
	for i := range b.N {
		if err := s.Mark(strconv.Itoa(i), src); err != nil {
			b.Fatal(err)
		}
	}
}
