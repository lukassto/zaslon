package uiserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLinkFileIsPrivateAndHoldsTheLink(t *testing.T) {
	t.Parallel()
	link := "http://127.0.0.1:47650/?t=abc&x=\"<>"
	lf, err := WriteLinkFile("zaslon-ui-test-", link)
	if err != nil {
		t.Fatal(err)
	}
	defer lf.Remove()
	fi, err := os.Stat(lf.Path())
	if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("%v %v", fi, err)
	}
	if di, _ := os.Stat(filepath.Dir(lf.Path())); runtime.GOOS != "windows" && di.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode %v", di.Mode())
	}
	raw, _ := os.ReadFile(lf.Path())
	if strings.Contains(string(raw), `"<>`) || !strings.Contains(string(raw), "http-equiv=\"refresh\"") {
		t.Fatalf("%s", raw)
	}
	lf.Remove()
	if _, err := os.Stat(lf.Path()); err == nil {
		t.Fatal("the file is still there")
	}
}

func TestNoBrowserWithoutDisplayOrOverSSH(t *testing.T) {
	t.Parallel()
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if runtime.GOOS == "linux" && OpenBrowser(context.Background(), "/nonexistent", env(map[string]string{})) {
		t.Error("xdg-open was started without a display")
	}
	if OpenBrowser(context.Background(), "/nonexistent", env(map[string]string{"SSH_CONNECTION": "1 2 3 4", "DISPLAY": ":0"})) {
		t.Error("a browser was started over SSH")
	}
}

// TestSecondStartGetsAFreshLink runs a real server on a real port, like two
// terminals would, and goes through the control endpoint and the cookie.
func TestSecondStartGetsAFreshLink(t *testing.T) {
	t.Parallel()
	cfg, _ := DefaultConfig()
	fb := &fakeBackend{}
	s, err := New(Options{Config: cfg, Reads: fb, Writes: fb, Static: testStatic(), Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Listen(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = s.Serve(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	path := filepath.Join(t.TempDir(), "ui-instance.json")
	if err := WriteInstance(path, Instance{PID: os.Getpid(), Port: s.Port(), Secret: s.Secret(), Version: "x"}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("instance file mode %v", fi.Mode())
	}
	in, ok := ReadInstance(path)
	if !ok {
		t.Fatal("no instance")
	}
	link, err := AskForLink(context.Background(), in, cfg.Control)
	if err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	resp, err := getWith(client, link) // the redirect to / carries the cookie
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "theme.css") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	// The same link is used up.
	again, err := getWith(&http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, link)
	if err != nil {
		t.Fatal(err)
	}
	_ = again.Body.Close()
	if again.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a second use answered %d", again.StatusCode)
	}
	// A stale record: nothing answers, so the caller starts its own server.
	in.Port = 1
	if _, err := AskForLink(context.Background(), in, cfg.Control); err == nil {
		t.Fatal("a stale record produced a link")
	}
	in.Port, in.Secret = s.Port(), "wrong"
	if _, err := AskForLink(context.Background(), in, cfg.Control); err == nil {
		t.Fatal("a wrong secret produced a link")
	}
	RemoveInstance(path)
	if _, ok := ReadInstance(path); ok {
		t.Fatal("the record survived")
	}
}

// impostor answers on the recorded port like a stale record's new owner would.
func impostor(t *testing.T, handler http.HandlerFunc) Instance {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return Instance{PID: 1, Port: port, Secret: "s3cret", Version: "x"}
}

func TestAskForLinkDistrustsWhatAnswersOnTheRecordedPort(t *testing.T) {
	t.Parallel()
	cfg, _ := DefaultConfig()
	good := "?t=" + strings.Repeat("ab", 16)
	reply := func(link, proof string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(ControlReply{Link: link, Proof: proof})
		}
	}
	cases := map[string]http.HandlerFunc{
		"a link to another site":    reply("https://evil.example/"+good, "x"),
		"a link without a proof":    reply("http://127.0.0.1:1/"+good, ""),
		"a proof of another secret": reply("http://127.0.0.1:1/"+good, controlProof("other", "n", "l")),
	}
	for name, h := range cases {
		in := impostor(t, h)
		if link, err := AskForLink(context.Background(), in, cfg.Control); err == nil {
			t.Errorf("%s: accepted %q", name, link)
		}
	}
	// Even a proof made with the right secret does not make a foreign link good:
	// the nonce is the caller's, so the impostor cannot know it anyway, and the
	// shape check is the second line.
	in := impostor(t, func(w http.ResponseWriter, r *http.Request) {
		link := "https://evil.example/" + good
		_ = json.NewEncoder(w).Encode(ControlReply{Link: link, Proof: controlProof("s3cret", r.Header.Get(cfg.Control.NonceHeader), link)})
	})
	if _, err := AskForLink(context.Background(), in, cfg.Control); err == nil || errors.Is(err, ErrNoServer) {
		t.Errorf("a foreign link with a valid proof: %v", err)
	}
	// Nothing listens: the record is stale.
	in.Port = 1
	if _, err := AskForLink(context.Background(), in, cfg.Control); !errors.Is(err, ErrNoServer) {
		t.Errorf("a stale record: %v", err)
	}
}

func TestConfigRefusesAWeakServer(t *testing.T) {
	t.Parallel()
	cases := map[string]func(*Config){
		"another bind address": func(c *Config) { c.Network.Bind = "0.0.0.0" },
		"a weak ticket":        func(c *Config) { c.Ticket.Bytes = 4 },
		"no csp":               func(c *Config) { c.Headers.CSP = "" },
		"no failure limit":     func(c *Config) { c.Session.MaxFailures = 0 },
		"a bad port range":     func(c *Config) { c.Network.PortMax = 100 },
	}
	for name, mutate := range cases {
		c, _ := DefaultConfig()
		mutate(&c)
		if c.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := ParseConfig([]byte("version: 1\nhost: 0.0.0.0\n")); err == nil {
		t.Error("a host key was accepted")
	}
}

func TestPortOutsideTheRangeIsIgnored(t *testing.T) {
	t.Parallel()
	cfg, _ := DefaultConfig()
	fb := &fakeBackend{}
	s, _ := New(Options{Config: cfg, Reads: fb, Writes: fb, Static: testStatic(), Port: 80, Now: time.Now})
	if err := s.Listen(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.listener.Close() }()
	if s.Port() == 80 || s.Port() < cfg.Network.PortMin {
		t.Fatalf("port %d", s.Port())
	}
}

func getWith(c *http.Client, link string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}
