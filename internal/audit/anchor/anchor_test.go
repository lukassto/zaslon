package anchor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// memFS is an in-memory FS.
type memFS struct {
	mu    sync.Mutex
	files map[string][]byte
}

func newMemFS() *memFS { return &memFS{files: map[string][]byte{}} }

func (m *memFS) ReadFile(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return append([]byte(nil), d...), nil
}

func (m *memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[name] = append([]byte(nil), data...)
	return nil
}

// fakeRunner records calls and answers from a function.
type fakeRunner struct {
	calls []string
	stdin [][]byte
	do    func(name string, args []string, stdin []byte) ([]byte, error)
}

func (r *fakeRunner) Run(_ context.Context, name string, args []string, stdin []byte) ([]byte, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	r.stdin = append(r.stdin, stdin)
	if r.do != nil {
		return r.do(name, args, stdin)
	}
	return nil, nil
}

func mustConfig(t *testing.T) Config {
	t.Helper()
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// writeLog appends n entries to a fresh log and returns its path.
func writeLog(t *testing.T, n int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		e := audit.Entry{Event: "pre", Tool: "Bash", Verdict: "allow", Rule: "r" + string(rune('a'+i))}
		if err := log.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func scan(t *testing.T, path string, anchors []Anchor, pub string) (audit.Report, Result) {
	t.Helper()
	c := NewCollector(anchors)
	rep, err := audit.Scan(path, c.Visit)
	if err != nil {
		t.Fatal(err)
	}
	return rep, Check(anchors, c, pub)
}

func anchorOf(t *testing.T, path, prev string, s Signer) Anchor {
	t.Helper()
	rep, err := audit.Verify(path)
	if err != nil || !rep.OK {
		t.Fatalf("verify: %v %+v", err, rep)
	}
	a, err := Make(mustConfig(t), Head{Count: rep.Entries, Hash: rep.LastHash}, prev, t0, s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func testSigner(t *testing.T, seed byte) Signer {
	t.Helper()
	k := Keys{Vault: FileVault{FS: newMemFS(), Path: "k", Mode: 0o600}, Rand: bytes.NewReader(bytes.Repeat([]byte{seed}, 64))}
	if _, err := k.Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	s, err := k.Signer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDefaultConfigIsValid(t *testing.T) {
	c := mustConfig(t)
	if c.MaxAge != 168*time.Hour || c.Files.KeyMode != 0o600 {
		t.Errorf("defaults changed: %+v", c)
	}
	if _, err := ParseConfig([]byte("version: 1\nbogus: 1\n")); err == nil {
		t.Error("unknown key accepted")
	}
}

func TestAnchorHashAndSignature(t *testing.T) {
	s := testSigner(t, 7)
	a := anchorOf(t, writeLog(t, 3), audit.Genesis, s)
	got, err := Parse(a.Line())
	if err != nil || got != a {
		t.Fatalf("round trip: %v", err)
	}
	if !a.VerifySig(a.Pub) {
		t.Error("own signature does not verify")
	}
	other := testSigner(t, 8)
	if a.VerifySig(hex.EncodeToString(other.Public())) {
		t.Error("signature verifies under another key")
	}
	edited := strings.Replace(string(a.Line()), `"count":3`, `"count":2`, 1)
	if _, err := Parse([]byte(edited)); err == nil {
		t.Error("an edited anchor parses")
	}
}

// TestTamperScenarios is the core claim: each rewrite verifies as a plain
// chain (or breaks it only where the chain can see) and is caught by an anchor.
func TestTamperScenarios(t *testing.T) {
	read := func(p string) []string {
		raw, _ := os.ReadFile(p)
		return strings.SplitAfter(strings.TrimSuffix(string(raw), "\n"), "\n")
	}
	write := func(p string, lines []string) {
		out := strings.Join(lines, "")
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		if err := os.WriteFile(p, []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name      string
		tamper    func(p string)
		chainOK   bool // the plain chain check still passes
		wantCodes []string
	}{
		{"truncate tail", func(p string) { write(p, read(p)[:3]) }, true, []string{ProblemShort}},
		{"rewrite whole file", func(p string) {
			_ = os.Remove(p)
			log, _ := audit.Open(p)
			for range 5 {
				_ = log.Append(audit.Entry{Event: "pre", Tool: "Bash", Verdict: "allow", Rule: "x"})
			}
		}, true, []string{ProblemHeadChanged}},
		{"delete first entry", func(p string) { write(p, read(p)[1:]) }, true, []string{ProblemShort}},
		{"reorder", func(p string) {
			l := read(p)
			l[1], l[2] = l[2], l[1]
			write(p, l)
		}, false, []string{ProblemHeadChanged}},
		{"delete middle", func(p string) {
			l := read(p)
			write(p, append(l[:2:2], l[3:]...))
		}, false, []string{ProblemShort}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeLog(t, 5)
			a := anchorOf(t, path, audit.Genesis, nil)
			tt.tamper(path)
			rep, res := scan(t, path, []Anchor{a}, "")
			if rep.OK != tt.chainOK {
				t.Errorf("plain chain OK = %v, want %v", rep.OK, tt.chainOK)
			}
			if !tt.chainOK {
				return // the broken chain already fails, the anchor adds nothing to prove
			}
			if res.OK() {
				t.Fatal("the anchor did not notice the tamper")
			}
			if got := res.Problems[0].Code; got != tt.wantCodes[0] {
				t.Errorf("problem %q, want %q", got, tt.wantCodes[0])
			}
		})
	}
	t.Run("reorder and delete middle break the chain itself", func(t *testing.T) {
		for _, tt := range tests[3:] {
			path := writeLog(t, 5)
			tt.tamper(path)
			if rep, _ := audit.Verify(path); rep.OK {
				t.Errorf("%s: chain still verifies", tt.name)
			}
		}
	})
	t.Run("untouched log matches", func(t *testing.T) {
		path := writeLog(t, 5)
		a := anchorOf(t, path, audit.Genesis, nil)
		if _, res := scan(t, path, []Anchor{a}, ""); !res.OK() {
			t.Errorf("problems: %+v", res.Problems)
		}
	})
	t.Run("appending after the anchor is fine", func(t *testing.T) {
		path := writeLog(t, 5)
		a := anchorOf(t, path, audit.Genesis, nil)
		log, _ := audit.Open(path)
		_ = log.Append(audit.Entry{Event: "pre", Verdict: "allow"})
		if _, res := scan(t, path, []Anchor{a}, ""); !res.OK() {
			t.Errorf("problems: %+v", res.Problems)
		}
	})
}

func TestCheckAnchorStore(t *testing.T) {
	path := writeLog(t, 4)
	s := testSigner(t, 7)
	pub := hex.EncodeToString(s.Public())
	a1 := anchorOf(t, path, audit.Genesis, s)
	log, _ := audit.Open(path)
	_ = log.Append(audit.Entry{Event: "pre", Verdict: "ask", Rule: "z"})
	a2 := anchorOf(t, path, a1.Hash, s)
	unsigned := anchorOf(t, path, a2.Hash, nil)
	forged := a2
	forged.Sig = strings.Repeat("0", len(a2.Sig))
	other := testSigner(t, 8)
	tests := []struct {
		name    string
		anchors []Anchor
		pub     string
		want    string
	}{
		{"chain of two", []Anchor{a1, a2}, pub, ""},
		{"gap in the store", []Anchor{a2}, pub, ProblemPrevLink},
		{"reordered store", []Anchor{a2, a1}, pub, ProblemPrevLink},
		{"unsigned under a pinned key", []Anchor{a1, a2, unsigned}, pub, ProblemUnsigned},
		{"forged signature", []Anchor{a1, forged}, pub, ProblemBadSig},
		{"other key", []Anchor{a1, a2}, hex.EncodeToString(other.Public()), ProblemWrongKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, res := scan(t, path, tt.anchors, tt.pub)
			switch {
			case tt.want == "" && !res.OK():
				t.Errorf("unexpected %+v", res.Problems)
			case tt.want != "" && !hasCode(res, tt.want):
				t.Errorf("want %s, got %+v", tt.want, res.Problems)
			}
		})
	}
}

func hasCode(r Result, code string) bool {
	for _, p := range r.Problems {
		if p.Code == code {
			return true
		}
	}
	return false
}

func TestLocatorFindsBareHead(t *testing.T) {
	path := writeLog(t, 3)
	rep, _ := audit.Verify(path)
	loc := &Locator{Hash: rep.LastHash}
	if _, err := audit.Scan(path, loc.Visit); err != nil || loc.At != 3 || loc.Position() != "3" {
		t.Errorf("at %d err %v", loc.At, err)
	}
	miss := &Locator{Hash: strings.Repeat("a", 64)}
	_, _ = audit.Scan(path, miss.Visit)
	if miss.At != 0 {
		t.Error("found a hash that is not there")
	}
}

func TestMakeRefusesEmptyLog(t *testing.T) {
	if _, err := Make(mustConfig(t), Head{}, audit.Genesis, t0, nil); err == nil {
		t.Error("anchored an empty log")
	}
}

func TestFileStoreAppendsAndRefusesFork(t *testing.T) {
	m := newMemFS()
	st := FileStore{FS: m, Path: "/managed/a.jsonl", Mode: 0o644}
	path := writeLog(t, 2)
	a1 := anchorOf(t, path, audit.Genesis, nil)
	if err := st.Put(t.Context(), a1); err != nil {
		t.Fatal(err)
	}
	if err := st.Put(t.Context(), a1); err == nil {
		t.Error("the same anchor was appended twice (a fork)")
	}
	prev, err := st.PrevHash()
	if err != nil || prev != a1.Hash {
		t.Errorf("prev %q %v", prev, err)
	}
	m.files[st.Path] = append(m.files[st.Path], []byte("garbage\n")...)
	if _, err := st.Load(); err == nil {
		t.Error("a damaged store loaded")
	}
	if all, err := (FileStore{FS: newMemFS(), Path: "x"}).Load(); err != nil || all != nil {
		t.Errorf("missing store: %v %v", all, err)
	}
}

func TestCommandAndWriterSinks(t *testing.T) {
	a := anchorOf(t, writeLog(t, 1), audit.Genesis, nil)
	r := &fakeRunner{}
	var buf bytes.Buffer
	err := Publish(t.Context(), a, WriterSink{W: &buf}, CommandSink{Run: r, Command: "logger -t zaslon", Shell: "sh"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(buf.String()); got != string(a.Line()) {
		t.Errorf("printed %q", got)
	}
	if len(r.calls) != 1 || r.calls[0] != "sh -c logger -t zaslon" || !bytes.Contains(r.stdin[0], a.Line()) {
		t.Errorf("command call %v", r.calls)
	}
	fail := &fakeRunner{do: func(string, []string, []byte) ([]byte, error) { return nil, errors.New("boom") }}
	err = Publish(t.Context(), a, CommandSink{Run: fail, Command: "x", Shell: "sh"}, WriterSink{W: &buf})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("a failing sink was hidden: %v", err)
	}
	if err := (CommandSink{Run: r, Command: " ", Shell: "sh"}).Put(t.Context(), a); err == nil {
		t.Error("empty command accepted")
	}
}

func TestVaults(t *testing.T) {
	cfg := mustConfig(t)
	secrets := map[string]string{}
	run := &fakeRunner{do: func(name string, args []string, stdin []byte) ([]byte, error) {
		switch {
		case name == cfg.Keychain.SecurityTool && args[0] == "add-generic-password":
			secrets["kc"] = args[len(args)-1]
		case name == cfg.Keychain.SecurityTool:
			return []byte(secrets["kc"] + "\n"), nil
		case name == cfg.Keychain.SecretTool && args[0] == "store":
			secrets["st"] = string(stdin)
		case name == cfg.Keychain.SecretTool && args[0] == "lookup":
			return []byte(secrets["st"]), nil
		}
		return nil, nil
	}}
	file := FileVault{FS: newMemFS(), Path: "/cfg/key", Mode: 0o600}
	for _, tt := range []struct {
		goos, name string
		protected  bool
	}{{"darwin", "keychain", true}, {"linux", "secret-service", true}} {
		v := ChooseVault(t.Context(), tt.goos, cfg, run, file)
		if v.Name() != tt.name || v.Protected() != tt.protected {
			t.Fatalf("%s: got %s", tt.goos, v.Name())
		}
		k := Keys{Vault: v}
		pub, err := k.Create(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		s, err := k.Signer(t.Context())
		if err != nil || !bytes.Equal(s.Public(), pub) {
			t.Fatalf("%s: signer %v", tt.name, err)
		}
	}
	// A keychain secret travels as an argument, a Secret Service secret on stdin.
	if len(run.stdin[0]) != 0 {
		t.Error("keychain call used stdin")
	}
	missing := &fakeRunner{do: func(string, []string, []byte) ([]byte, error) { return nil, errors.New("not found") }}
	v := ChooseVault(t.Context(), "linux", cfg, missing, file)
	if v.Name() != "file" || v.Protected() {
		t.Errorf("without secret-tool want the file vault, got %s", v.Name())
	}
	if _, err := (Keys{Vault: v}).Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	raw, _ := file.FS.ReadFile(file.Path)
	if len(strings.TrimSpace(string(raw))) != ed25519.SeedSize*2 {
		t.Errorf("stored secret %q", raw)
	}
	if _, err := (Keys{Vault: FileVault{FS: newMemFS(), Path: "none"}}).Signer(t.Context()); err == nil {
		t.Error("missing key loaded")
	}
	file.FS.(*memFS).files[file.Path] = []byte("zz\n")
	if _, err := (Keys{Vault: file}).Signer(t.Context()); err == nil {
		t.Error("damaged key loaded")
	}
}

func TestAssess(t *testing.T) {
	cfg := mustConfig(t)
	path := writeLog(t, 2)
	s := testSigner(t, 7)
	pub := hex.EncodeToString(s.Public())
	signed := anchorOf(t, path, audit.Genesis, s)
	plain := anchorOf(t, path, audit.Genesis, nil)
	tests := []struct {
		name    string
		exists  bool
		anchors []Anchor
		now     time.Time
		want    Level
		stale   bool
	}{
		{"no log", false, nil, t0, LevelNone, false},
		{"chain only", true, nil, t0, LevelChain, false},
		{"anchored", true, []Anchor{plain}, t0.Add(time.Hour), LevelAnchored, false},
		{"signed", true, []Anchor{signed}, t0.Add(time.Hour), LevelSigned, false},
		{"stale", true, []Anchor{signed}, t0.Add(cfg.MaxAge + time.Hour), LevelSigned, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, res := scan(t, path, tt.anchors, "")
			if tt.name == "signed" || tt.name == "stale" {
				_, res = scan(t, path, tt.anchors, pub)
			}
			a := Assess(cfg, tt.exists, res, tt.now)
			if a.Level != tt.want || a.Stale != tt.stale {
				t.Errorf("got %+v", a)
			}
		})
	}
	other := anchorOf(t, writeLog(t, 2), audit.Genesis, nil)
	_, res := scan(t, path, []Anchor{other}, "")
	if got := Assess(cfg, true, res, t0).Level; got != LevelBroken {
		t.Errorf("mismatching anchor: %s", got)
	}
}
