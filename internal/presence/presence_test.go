package presence

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

func mustConfig(t *testing.T) Config {
	t.Helper()
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestDefaultConfigIsStrict(t *testing.T) {
	c := mustConfig(t)
	if !c.Required || c.MinStrength.UI != Strong || c.Grace.Default != 5*time.Minute || c.Grace.Max != 15*time.Minute {
		t.Errorf("defaults = %+v", c)
	}
	if c.Providers[0].Name != LocalAuth || c.Providers[len(c.Providers)-1].Name != Terminal {
		t.Errorf("order = %+v", c.Providers)
	}
}

func TestParseConfigRejects(t *testing.T) {
	good := string(presenceYAML)
	tests := map[string]string{
		"unknown key":      good + "\nextra: 1\n",
		"unknown provider": strings.Replace(good, "name: polkit,", "name: magic,", 1),
		"bad strength":     strings.Replace(good, "ui: strong", "ui: mighty", 1),
		"relative tool":    strings.Replace(good, "/usr/bin/osascript", "osascript", 1),
		"grace over max":   strings.Replace(good, "default: 5m", "default: 20m", 1),
		"no timeout":       strings.Replace(good, "timeout: 120s", "timeout: 0s", 1),
	}
	for name, y := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseConfig([]byte(y)); err == nil {
				t.Error("accepted")
			}
		})
	}
}

func TestBuildKeepsTheProvidersOfTheSystem(t *testing.T) {
	cfg := mustConfig(t)
	impl := map[string]Provider{LocalAuth: Fake{}, Polkit: Fake{}, Terminal: NewTerminal()}
	names := func(c Chain) string {
		n := make([]string, 0, len(c.Links))
		for _, l := range c.Links {
			n = append(n, l.Name)
		}
		return strings.Join(n, ",")
	}
	for goos, want := range map[string]string{"darwin": "localauth,terminal", "linux": "polkit,terminal", "windows": "terminal"} {
		if got := names(Build(cfg, goos, impl)); got != want {
			t.Errorf("%s: %s, want %s", goos, got, want)
		}
	}
	if got := names(Build(cfg, "darwin", map[string]Provider{})); got != "" {
		t.Errorf("without code for any provider: %q", got)
	}
}

func TestChain(t *testing.T) {
	strong := func(r Result) Link { return Link{Name: "a", Strength: Strong, P: Fake{Result: r}} }
	second := func(r Result, asked *[]Action) Link {
		return Link{Name: "b", Strength: Strong, P: Fake{Result: r, Asked: asked}}
	}
	weak := Link{Name: Terminal, Strength: Weak, P: NewTerminal()}
	tests := []struct {
		name     string
		links    []Link
		min      Strength
		terminal bool
		want     string
		err      error
	}{
		{"first grants", []Link{strong(Granted), second(Denied, nil)}, Strong, false, "a", nil},
		{"falls through", []Link{strong(Unavailable), second(Granted, nil)}, Strong, false, "b", nil},
		{"denied ends the chain", []Link{strong(Denied), second(Granted, nil)}, Strong, false, "", ErrDenied},
		{"none works", []Link{strong(Unavailable), second(Unavailable, nil)}, Strong, false, "", ErrNoProvider},
		{"empty chain", nil, Weak, true, "", ErrNoProvider},
		{"terminal counts after a yes", []Link{strong(Unavailable), weak}, Weak, true, Terminal, nil},
		{"terminal needs the yes", []Link{weak}, Weak, false, "", ErrNoProvider},
		{"weak never counts when strong is needed", []Link{weak}, Strong, true, "", ErrNoProvider},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proof, tried, err := Chain{Links: tt.links}.Check(context.Background(), Action{Terminal: tt.terminal}, tt.min)
			if !errors.Is(err, tt.err) || proof.Provider != tt.want {
				t.Errorf("proof %+v err %v tried %v", proof, err, tried)
			}
		})
	}
}

func TestDeniedProviderIsNotFollowedByAnother(t *testing.T) {
	var asked []Action
	c := Chain{Links: []Link{
		{Name: "a", Strength: Strong, P: Fake{Result: Denied}},
		{Name: "b", Strength: Strong, P: Fake{Result: Granted, Asked: &asked}},
	}}
	if _, _, err := c.Check(context.Background(), Action{}, Strong); !errors.Is(err, ErrDenied) || len(asked) != 0 {
		t.Errorf("err %v asked %d", err, len(asked))
	}
}

func TestReasonText(t *testing.T) {
	c := mustConfig(t)
	tests := []struct{ in, want string }{
		{"release ~/work for 4h", "Zaslon: release ~/work for 4h"},
		{"a\nb\tc  d", "Zaslon: a b c d"},
		{"x\u202ey", "Zaslon: x y"}, // bidirectional override is dropped
		{"", "Zaslon: cmd"},
		{strings.Repeat("a", 500), "Zaslon: " + strings.Repeat("a", c.Reason.MaxLength-len("Zaslon: ")-1) + "…"},
	}
	for _, tt := range tests {
		if got := c.ReasonText(Action{Command: "cmd", Text: tt.in}); got != tt.want {
			t.Errorf("%q: got %q, want %q", tt.in, got, tt.want)
		}
	}
}

type fakeRunner struct {
	out   string
	exit  int
	err   error
	calls [][]string
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string) ([]byte, int, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return []byte(f.out), f.exit, f.err
}

func TestLocalAuth(t *testing.T) {
	c := mustConfig(t)
	tests := []struct {
		name string
		r    fakeRunner
		want Result
	}{
		{"granted", fakeRunner{out: "granted\n"}, Granted},
		{"denied", fakeRunner{out: "denied\n"}, Denied},
		{"timeout is a no", fakeRunner{out: "timeout\n"}, Denied},
		{"unavailable", fakeRunner{out: "unavailable\n"}, Unavailable},
		{"garbage is not a yes", fakeRunner{out: "granted but\n"}, Unavailable},
		{"empty", fakeRunner{}, Unavailable},
		{"tool fails", fakeRunner{out: "granted\n", exit: 1}, Unavailable},
		{"tool missing", fakeRunner{err: errors.New("no such file")}, Unavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := NewLocalAuth(&tt.r, c).Check(context.Background(), Action{Text: "release ~/x for 4h"})
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			call := tt.r.calls[0]
			if call[0] != "/usr/bin/osascript" || call[len(call)-2] != "Zaslon: release ~/x for 4h" || call[len(call)-1] != "120" {
				t.Errorf("call = %q", call)
			}
		})
	}
	if got, _ := NewLocalAuth(nil, c).Check(context.Background(), Action{}); got != Unavailable {
		t.Error("no runner must be unavailable")
	}
}

func TestPolkitExitCodes(t *testing.T) {
	c := mustConfig(t)
	for exit, want := range map[int]Result{0: Granted, 1: Denied, 2: Unavailable, 3: Denied, 126: Unavailable, 127: Unavailable, 9: Unavailable} {
		r := fakeRunner{exit: exit}
		if got, _ := NewPolkit(&r, c, "42").Check(context.Background(), Action{}); got != want {
			t.Errorf("exit %d: got %v, want %v", exit, got, want)
		}
	}
	r := fakeRunner{err: errors.New("missing")}
	if got, _ := NewPolkit(&r, c, "42").Check(context.Background(), Action{}); got != Unavailable {
		t.Error("a missing pkcheck must fall through")
	}
	r = fakeRunner{}
	NewPolkit(&r, c, "42").Check(context.Background(), Action{})
	if got := strings.Join(r.calls[0], " "); got != "/usr/bin/pkcheck --action-id org.freedesktop.policykit.exec --process 42 --allow-user-interaction" {
		t.Errorf("call = %s", got)
	}
}

type memFS struct{ files map[string][]byte }

func (m *memFS) ReadFile(n string) ([]byte, error) {
	if b, ok := m.files[n]; ok {
		return b, nil
	}
	return nil, fs.ErrNotExist
}

func (m *memFS) WriteFile(n string, b []byte, _ fs.FileMode) error {
	m.files[n] = b
	return nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newGrace(t *testing.T) (Grace, *clock, *memFS) {
	t.Helper()
	m := &memFS{files: map[string][]byte{}}
	clk := &clock{t: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	return Grace{FS: m, Path: "/g.json", Mode: 0o600, Cfg: mustConfig(t).Grace, Now: clk.now}, clk, m
}

func TestGraceWindow(t *testing.T) {
	g, clk, _ := newGrace(t)
	if _, err := g.Grant(KindTTY, "tty=1", "localauth", Strong, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Valid(KindTTY, "tty=1", Strong, ""); !ok {
		t.Fatal("not valid right after the grant")
	}
	clk.t = clk.t.Add(4*time.Minute + 59*time.Second)
	if _, ok := g.Valid(KindTTY, "tty=1", Strong, ""); !ok {
		t.Error("not valid before the end")
	}
	clk.t = clk.t.Add(2 * time.Second)
	if _, ok := g.Valid(KindTTY, "tty=1", Strong, ""); ok {
		t.Error("valid after the end")
	}
}

func TestGraceUseNeverExtends(t *testing.T) {
	g, clk, _ := newGrace(t)
	first, _ := g.Grant(KindTTY, "tty=1", "x", Strong, 5*time.Minute)
	clk.t = clk.t.Add(4 * time.Minute)
	again, _ := g.Grant(KindTTY, "tty=1", "x", Strong, 5*time.Minute)
	if !again.Expires.Equal(first.Expires) {
		t.Errorf("a second grant moved the end: %v to %v", first.Expires, again.Expires)
	}
}

func TestGraceBinding(t *testing.T) {
	g, _, _ := newGrace(t)
	_, _ = g.Grant(KindTTY, "tty=ttys001;sid=1;uid=501;boot=a", "x", Strong, time.Minute)
	for _, bind := range []string{"tty=ttys002;sid=1;uid=501;boot=a", "tty=ttys001;sid=2;uid=501;boot=a", "tty=ttys001;sid=1;uid=0;boot=a", "tty=ttys001;sid=1;uid=501;boot=b", ""} {
		if _, ok := g.Valid(KindTTY, bind, Weak, ""); ok {
			t.Errorf("reused for %q", bind)
		}
	}
	if _, ok := g.Valid(KindToken, "tty=ttys001;sid=1;uid=501;boot=a", Weak, ""); ok {
		t.Error("a terminal record served a token")
	}
}

func TestGraceNeedsAStrongProofAndAWindow(t *testing.T) {
	g, _, m := newGrace(t)
	_, _ = g.Grant(KindTTY, "t", "terminal", Weak, time.Minute)
	_, _ = g.Grant(KindTTY, "t", "x", Strong, 0)
	_, _ = g.Grant(KindTTY, "", "x", Strong, time.Minute)
	if len(m.files) != 0 {
		t.Error("a record was written")
	}
}

func TestGraceCapsTheWindowAndRejectsForgedLongRecords(t *testing.T) {
	g, clk, m := newGrace(t)
	r, _ := g.Grant(KindTTY, "t", "x", Strong, 24*time.Hour)
	if r.Expires.Sub(r.Created) != 15*time.Minute {
		t.Errorf("window = %v", r.Expires.Sub(r.Created))
	}
	forged := `{"v":1,"records":[{"kind":"tty","bind":"u","strength":"strong","via":"x","created":"2026-12-10T12:00:00Z","expires":"2026-12-11T12:00:00Z"}]}`
	m.files["/g.json"] = []byte(forged)
	if _, ok := g.Valid(KindTTY, "u", Strong, ""); ok {
		t.Error("a record longer than the maximum was accepted")
	}
	future := `{"v":1,"records":[{"kind":"tty","bind":"u","strength":"strong","via":"x","created":"2026-12-10T13:00:00Z","expires":"2026-12-10T13:05:00Z"}]}`
	m.files["/g.json"] = []byte(future)
	clk.t = clk.t.Add(62 * time.Minute)
	if _, ok := g.Valid(KindTTY, "u", Strong, ""); !ok {
		t.Error("control: the record is in its window")
	}
	clk.t = clk.t.Add(-62 * time.Minute)
	if _, ok := g.Valid(KindTTY, "u", Strong, ""); ok {
		t.Error("a record from the future was accepted")
	}
}

func TestGraceDamagedFileGrantsNothing(t *testing.T) {
	g, _, m := newGrace(t)
	for _, raw := range []string{"{", `{"v":9,"records":[]}`, ""} {
		m.files["/g.json"] = []byte(raw)
		if _, ok := g.Valid(KindTTY, "t", Weak, ""); ok {
			t.Errorf("%q granted", raw)
		}
	}
}

func TestGraceViaAndMaxRecords(t *testing.T) {
	g, _, m := newGrace(t)
	_, _ = g.Grant(KindTTY, "t", "localauth", Strong, time.Minute)
	if _, ok := g.Valid(KindTTY, "t", Strong, "factor"); ok {
		t.Error("a prompt window served a factor check")
	}
	for i := range 20 {
		_, _ = g.Grant(KindTTY, string(rune('a'+i)), "x", Strong, time.Minute)
	}
	if n := strings.Count(string(m.files["/g.json"]), `"kind"`); n != g.Cfg.MaxRecords {
		t.Errorf("%d records, want %d", n, g.Cfg.MaxRecords)
	}
}

func TestTokenIsHashedOnDisk(t *testing.T) {
	g, _, m := newGrace(t)
	tok, err := g.NewToken()
	if err != nil || len(tok) != 2*g.Cfg.TokenBytes {
		t.Fatalf("token %q %v", tok, err)
	}
	_, _ = g.Grant(KindToken, TokenBind(tok), "localauth", Strong, time.Minute)
	if strings.Contains(string(m.files["/g.json"]), tok) {
		t.Error("the token is on disk")
	}
	if _, ok := g.Valid(KindToken, TokenBind(tok), Strong, ""); !ok {
		t.Error("the holder of the token is refused")
	}
	if _, ok := g.Valid(KindToken, TokenBind("other"), Strong, ""); ok {
		t.Error("another token is accepted")
	}
}

func TestWindow(t *testing.T) {
	g := mustConfig(t).Grace
	for managed, want := range map[time.Duration]time.Duration{-1: 5 * time.Minute, 0: 0, time.Minute: time.Minute, time.Hour: 15 * time.Minute} {
		if got := g.Window(managed); got != want {
			t.Errorf("Window(%v) = %v, want %v", managed, got, want)
		}
	}
}

func TestResolveAndCheckAuto(t *testing.T) {
	terminal := Link{Name: Terminal, Strength: Weak, P: NewTerminal()}
	strong := func(f Fake) Link { return Link{Name: "s", Strength: Strong, P: f} }
	act := Action{Terminal: true}
	tests := []struct {
		name    string
		links   []Link
		min     Strength
		want    string // the provider that proves, "" for a refusal
		wantErr error
		resolve Strength
	}{
		{"strong installed, prompt granted", []Link{strong(Fake{Result: Granted}), terminal}, Auto, "s", nil, Strong},
		{"strong installed but failing: no fallback to the yes", []Link{strong(Fake{Result: Unavailable, Why: "unavailable"}), terminal}, Auto, "", ErrNoProvider, Strong},
		{"strong declined: no fallback", []Link{strong(Fake{Result: Denied}), terminal}, Auto, "", ErrDenied, Strong},
		{"strong installed, nobody to ask: the yes counts", []Link{strong(Fake{Result: Unavailable, Why: "no_agent"}), terminal}, Auto, Terminal, nil, Strong},
		{"strong not installed: the yes counts", []Link{strong(Fake{Result: Unavailable, NotInstalled: true}), terminal}, Auto, Terminal, nil, Weak},
		{"no strong provider at all", []Link{terminal}, Auto, Terminal, nil, Weak},
		{"managed weak keeps the yes", []Link{strong(Fake{Result: Unavailable, Why: "unavailable"}), terminal}, Weak, Terminal, nil, Weak},
		{"managed strong has no fallback", []Link{strong(Fake{Result: Unavailable, Why: "no_agent"}), terminal}, Strong, "", ErrNoProvider, Strong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Chain{Links: tt.links}
			if got := c.Resolve(context.Background(), tt.min); got != tt.resolve {
				t.Errorf("Resolve = %s, want %s", got, tt.resolve)
			}
			proof, _, err := c.CheckAuto(context.Background(), act, tt.min)
			if !errors.Is(err, tt.wantErr) || proof.Provider != tt.want {
				t.Errorf("proof %+v err %v", proof, err)
			}
		})
	}
}

func TestPolkitNoAgentIsTold(t *testing.T) {
	r := fakeRunner{exit: 2}
	if _, why := NewPolkit(&r, mustConfig(t), "1").Check(context.Background(), Action{}); why != "no_agent" {
		t.Errorf("why = %q", why)
	}
	r = fakeRunner{exit: 127}
	if _, why := NewPolkit(&r, mustConfig(t), "1").Check(context.Background(), Action{}); why == "no_agent" {
		t.Error("a broken pkcheck is not a missing agent")
	}
}
