package uiserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

const testPort = 47650

// seqReader gives different bytes on every read, so tokens differ and a test
// does not depend on real randomness.
type seqReader struct{ n uint64 }

func (r *seqReader) Read(p []byte) (int, error) {
	for i := 0; i < len(p); i += sha256.Size {
		r.n++
		sum := sha256.Sum256([]byte(strconv.FormatUint(r.n, 10)))
		copy(p[i:], sum[:])
	}
	return len(p), nil
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type rig struct {
	t   *testing.T
	s   *Server
	fb  *fakeBackend
	clk *clock
}

func newRig(t *testing.T) *rig {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	fb, clk := &fakeBackend{}, &clock{t: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)}
	s, err := New(Options{Config: cfg, Reads: fb, Writes: fb, Static: testStatic(), Version: "9.9.9", Port: testPort, Now: clk.Now, Rand: &seqReader{}})
	if err != nil {
		t.Fatal(err)
	}
	return &rig{t: t, s: s, fb: fb, clk: clk}
}

type req struct {
	method, path, body string
	hdr                map[string]string
	cookie             *http.Cookie
	remote, host       string
}

func (r *rig) do(q req) *httptest.ResponseRecorder {
	r.t.Helper()
	httpReq := httptest.NewRequestWithContext(context.Background(), q.method, q.path, strings.NewReader(q.body))
	httpReq.RemoteAddr = orDefault(q.remote, "127.0.0.1:50000")
	httpReq.Host = orDefault(q.host, "127.0.0.1:"+strconv.Itoa(testPort))
	for k, v := range q.hdr {
		httpReq.Header.Set(k, v)
	}
	if q.cookie != nil {
		httpReq.AddCookie(q.cookie)
	}
	rec := httptest.NewRecorder()
	r.s.Handler().ServeHTTP(rec, httpReq)
	return rec
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// login trades a ticket for a cookie and reads the session key from the
// fragment of the redirect, the way the page does.
func (r *rig) login() (*http.Cookie, string) {
	r.t.Helper()
	link, err := r.s.NewTicket(time.Minute)
	if err != nil {
		r.t.Fatal(err)
	}
	rec := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(link, "http://127.0.0.1:"+strconv.Itoa(testPort))})
	if rec.Code != http.StatusSeeOther {
		r.t.Fatalf("launch answered %d: %s", rec.Code, rec.Body)
	}
	var ck *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "zaslon_ui" {
			ck = c
		}
	}
	if ck == nil {
		r.t.Fatal("no session cookie")
	}
	m := regexp.MustCompile(`^/#zk=([0-9a-f]+)$`).FindStringSubmatch(rec.Header().Get("Location"))
	if m == nil {
		r.t.Fatalf("no session key in the redirect: %q", rec.Header().Get("Location"))
	}
	return ck, m[1]
}

// read is a GET with the cookie and the session key.
func (r *rig) read(path string, ck *http.Cookie, key string) *httptest.ResponseRecorder {
	return r.do(req{method: http.MethodGet, path: path, cookie: ck, hdr: map[string]string{"X-Zaslon-CSRF": key}})
}

func (r *rig) write(method, path, body string, ck *http.Cookie, csrf string) *httptest.ResponseRecorder {
	return r.do(req{method: method, path: path, body: body, cookie: ck, hdr: map[string]string{
		"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin(), "Content-Type": "application/json", "Sec-Fetch-Site": "same-origin",
	}})
}

func code(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b uiapi.ErrorBody
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Error.Code
}

func TestGateRefusals(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, _ := r.login()
	cases := []struct {
		name   string
		q      req
		status int
		code   string
	}{
		{"peer is not loopback", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, remote: "192.168.1.5:5000"}, 403, "forbidden"},
		{"ipv6 peer that is not loopback", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, remote: "[2001:db8::1]:5000"}, 403, "forbidden"},
		{"rebound host name", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, host: "evil.example:47650"}, 421, "host"},
		{"right name wrong port", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, host: "127.0.0.1:8080"}, 421, "host"},
		{"host without port", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, host: "127.0.0.1"}, 421, "host"},
		{"other localhost port as origin", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, hdr: map[string]string{"Origin": "http://127.0.0.1:3000"}}, 403, "origin"},
		{"foreign origin on a read", req{method: http.MethodGet, path: "/api/v1/session", cookie: ck, hdr: map[string]string{"Origin": "https://evil.example"}}, 403, "origin"},
		{"rebound host name on the export", req{method: http.MethodGet, path: "/api/v1/activity/export", cookie: ck, host: "evil.example:47650"}, 421, "host"},
		{"foreign origin on the export", req{method: http.MethodGet, path: "/api/v1/activity/export", cookie: ck, hdr: map[string]string{"Origin": "https://evil.example"}}, 403, "origin"},
		{"no cookie on the export", req{method: http.MethodGet, path: "/api/v1/activity/export"}, 401, "unauthorized"},
		{"rebound host name on the bundle", req{method: http.MethodGet, path: "/api/v1/activity/export?format=bundle", cookie: ck, host: "evil.example:47650"}, 421, "host"},
		{"foreign origin on the bundle", req{method: http.MethodGet, path: "/api/v1/activity/export?format=bundle", cookie: ck, hdr: map[string]string{"Origin": "https://evil.example"}}, 403, "origin"},
		{"no cookie on the bundle", req{method: http.MethodGet, path: "/api/v1/activity/export?format=bundle"}, 401, "unauthorized"},
		{"no cookie on the search", req{method: http.MethodGet, path: "/api/v1/search?q=x"}, 401, "unauthorized"},
		{"no cookie on a read", req{method: http.MethodGet, path: "/api/v1/overview"}, 401, "unauthorized"},
		{"no cookie on static", req{method: http.MethodGet, path: "/css/tokens.css"}, 401, "unauthorized"},
		{"wrong cookie", req{method: http.MethodGet, path: "/api/v1/session", cookie: &http.Cookie{Name: "zaslon_ui", Value: "nope"}}, 401, "unauthorized"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := r.do(tc.q)
			if rec.Code != tc.status || code(t, rec) != tc.code {
				t.Fatalf("got %d %q, want %d %q", rec.Code, code(t, rec), tc.status, tc.code)
			}
		})
	}
}

func TestHeaders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, _ := r.login()
	for _, path := range []string{"/api/v1/session", "/", "/css/tokens.css", "/theme.css", "/nope", "/api/v1/nope"} {
		rec := r.do(req{method: http.MethodGet, path: path, cookie: ck})
		h := rec.Header()
		if !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'self'") || strings.Contains(h.Get("Content-Security-Policy"), "unsafe") {
			t.Errorf("%s: CSP %q", path, h.Get("Content-Security-Policy"))
		}
		if h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: headers %v", path, h)
		}
		for k := range h {
			if strings.HasPrefix(strings.ToLower(k), "access-control-") {
				t.Errorf("%s: CORS header %s", path, k)
			}
		}
	}
	// A refused request carries the headers too.
	if rec := r.do(req{method: http.MethodGet, path: "/", host: "evil:1"}); rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("an error page lacks the policy")
	}
}

func TestLaunchTicket(t *testing.T) {
	t.Parallel()
	t.Run("one use, then a cookie with the right flags and no token left", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		link, _ := r.s.NewTicket(time.Minute)
		path := strings.TrimPrefix(link, r.s.Origin())
		rec := r.do(req{method: http.MethodGet, path: path})
		if rec.Code != 303 || !strings.HasPrefix(rec.Header().Get("Location"), "/#zk=") {
			t.Fatalf("%d %v", rec.Code, rec.Header())
		}
		c := rec.Result().Cookies()[0]
		if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
			t.Fatalf("cookie %+v", c)
		}
		if again := r.do(req{method: http.MethodGet, path: path}); again.Code != 401 {
			t.Fatalf("a second use answered %d", again.Code)
		}
	})
	t.Run("expires after the lifetime", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		link, _ := r.s.NewTicket(r.s.LaunchTTL())
		r.clk.add(r.s.LaunchTTL() + time.Second)
		if rec := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(link, r.s.Origin())}); rec.Code != 401 {
			t.Fatalf("an old ticket answered %d", rec.Code)
		}
	})
	t.Run("the links are short lived", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		if r.RefreshTTLSeconds() != 15 || r.s.LaunchTTL() != 20*time.Second {
			t.Fatalf("ttl %v %v", r.s.RefreshTTL(), r.s.LaunchTTL())
		}
	})
	t.Run("the ticket never reaches a page body", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		link, _ := r.s.NewTicket(time.Minute)
		ticket := link[strings.Index(link, "t=")+2:]
		ck, _ := r.login()
		for _, p := range []string{"/", "/api/v1/session", "/main.js"} {
			if strings.Contains(r.do(req{method: http.MethodGet, path: p, cookie: ck}).Body.String(), ticket) {
				t.Errorf("%s carries the ticket", p)
			}
		}
	})
}

func TestWrongGuessesNeverLockOutTheOwner(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	// A stranger sends many wrong tickets, wrong cookies and requests with no cookie at all.
	for i := 0; i < 20; i++ {
		r.do(req{method: http.MethodGet, path: "/?t=wrong"})
		r.do(req{method: http.MethodGet, path: "/api/v1/overview"})
		r.do(req{method: http.MethodGet, path: "/api/v1/overview", cookie: &http.Cookie{Name: "zaslon_ui", Value: "stale"}})
	}
	if rec := r.read("/api/v1/session", ck, key); rec.Code != 200 {
		t.Fatalf("a valid session was refused: %d", rec.Code)
	}
	if rec := r.do(req{method: http.MethodGet, path: "/?t=wrong"}); rec.Code != 429 {
		t.Fatalf("a wrong ticket while throttled answered %d", rec.Code)
	}
	// A valid ticket still works while guesses are throttled.
	link, _ := r.s.NewTicket(time.Minute)
	if rec := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(link, r.s.Origin())}); rec.Code != 303 {
		t.Fatalf("a valid ticket was refused while throttled: %d", rec.Code)
	}
	// The right control secret works as well, a wrong one is refused.
	if rec := r.do(req{method: "POST", path: "/_control/ticket", hdr: map[string]string{"X-Zaslon-Control": r.s.Secret()}}); rec.Code != 200 {
		t.Fatalf("the control secret was refused: %d", rec.Code)
	}
	if rec := r.do(req{method: "POST", path: "/_control/ticket", hdr: map[string]string{"X-Zaslon-Control": "nope"}}); rec.Code != 429 {
		t.Fatalf("a wrong control secret while throttled: %d", rec.Code)
	}
	// The window slides: after it, a wrong guess is a plain 401 again.
	r.clk.add(61 * time.Second)
	if rec := r.do(req{method: http.MethodGet, path: "/?t=wrong"}); rec.Code != 401 {
		t.Fatalf("the throttle did not heal: %d", rec.Code)
	}
}

func TestMissingOrStaleCookieIsNotAFailure(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for i := 0; i < 50; i++ {
		r.do(req{method: http.MethodGet, path: "/api/v1/overview"})
	}
	if r.s.st.throttled() {
		t.Fatal("requests without a cookie throttled the server")
	}
}

func TestCookieAloneIsNotEnough(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	// What another web app on 127.0.0.1 can do: the browser sends it the cookie,
	// it fetches the page, but the key is only in the fragment of the redirect.
	page := r.do(req{method: http.MethodGet, path: "/", cookie: ck})
	if page.Code != 200 || strings.Contains(page.Body.String(), key) {
		t.Fatalf("the page holds the key or fails: %d", page.Code)
	}
	for _, p := range []string{"/api/v1/session", "/api/v1/overview", "/api/v1/activity/export", "/api/v1/query/views"} {
		for name, hdr := range map[string]map[string]string{"no key": nil, "wrong key": {"X-Zaslon-CSRF": "x"}} {
			rec := r.do(req{method: http.MethodGet, path: p, cookie: ck, hdr: hdr})
			if rec.Code != 403 || code(t, rec) != "csrf" {
				t.Errorf("%s with %s: %d %q", p, name, rec.Code, code(t, rec))
			}
		}
	}
	if rec := r.read("/api/v1/session", ck, key); rec.Code != 200 {
		t.Fatalf("the right key: %d", rec.Code)
	}
	// The key of another session is no key.
	_, other := r.login()
	if rec := r.read("/api/v1/session", ck, other); rec.Code != 403 {
		t.Fatalf("a key of another session: %d", rec.Code)
	}
	// The live feed takes the key as a query parameter, and nothing else does.
	if rec := r.do(req{method: http.MethodGet, path: "/api/v1/events?csrf=x", cookie: ck}); rec.Code != 403 {
		t.Fatalf("the feed with a wrong key: %d", rec.Code)
	}
	if rec := r.do(req{method: http.MethodGet, path: "/api/v1/session?csrf=" + key, cookie: ck}); rec.Code != 403 {
		t.Fatalf("a query key was accepted outside the feed: %d", rec.Code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/events?csrf="+key, nil)
	q.RemoteAddr, q.Host = "127.0.0.1:50000", "127.0.0.1:"+strconv.Itoa(testPort)
	q.AddCookie(ck)
	rec := httptest.NewRecorder()
	r.s.Handler().ServeHTTP(rec, q)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("the feed with the key: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestSessionsExpireAndTheTableIsCapped(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	r.clk.add(31 * time.Minute)
	if rec := r.read("/api/v1/session", ck, key); rec.Code != 401 {
		t.Fatalf("an idle session still works: %d", rec.Code)
	}
	var last *http.Cookie
	var lastKey string
	for i := 0; i < 40; i++ {
		last, lastKey = r.login()
		r.clk.add(time.Second)
	}
	if n := len(r.s.st.sessions); n > r.s.opt.Config.Session.MaxSessions {
		t.Fatalf("%d sessions", n)
	}
	if rec := r.read("/api/v1/session", last, lastKey); rec.Code != 200 {
		t.Fatalf("the newest session was evicted: %d", rec.Code)
	}
}

func (r *rig) RefreshTTLSeconds() int { return int(r.s.RefreshTTL() / time.Second) }

func TestChangesNeedEverything(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, csrf := r.login()
	const path = "/api/v1/releases"
	const body = `{"dir":"/work","for_seconds":3600,"subagents":false}`
	good := map[string]string{"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin(), "Content-Type": "application/json"}
	without := func(k string) map[string]string {
		m := map[string]string{}
		for a, b := range good {
			if a != k {
				m[a] = b
			}
		}
		return m
	}
	// Armed, so only the header under test fails.
	if rec := r.write("POST", "/api/v1/session/changes", `{"enabled":true}`, ck, csrf); rec.Code != 200 {
		t.Fatalf("arm: %d %s", rec.Code, rec.Body)
	}
	cases := []struct {
		name string
		hdr  map[string]string
		code string
	}{
		{"no csrf", without("X-Zaslon-CSRF"), "csrf"},
		{"wrong csrf", map[string]string{"X-Zaslon-CSRF": "x", "Origin": r.s.Origin(), "Content-Type": "application/json"}, "csrf"},
		{"no origin", without("Origin"), "origin"},
		{"foreign origin", map[string]string{"X-Zaslon-CSRF": csrf, "Origin": "https://evil.example", "Content-Type": "application/json"}, "origin"},
		{"cross-site fetch metadata", map[string]string{"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin(), "Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}, "origin"},
		{"form content type", map[string]string{"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin(), "Content-Type": "application/x-www-form-urlencoded"}, "bad_request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := r.do(req{method: "POST", path: path, body: body, cookie: ck, hdr: tc.hdr})
			if code(t, rec) != tc.code {
				t.Fatalf("got %d %q %s", rec.Code, code(t, rec), rec.Body)
			}
		})
	}
	if r.fb.changes != 0 {
		t.Fatalf("a refused request reached the backend %d times", r.fb.changes)
	}
	if rec := r.write("POST", path, body, ck, csrf); rec.Code != 200 || r.fb.changes != 1 {
		t.Fatalf("a good change: %d %s", rec.Code, rec.Body)
	}
}

func TestReadOnlyByDefault(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, csrf := r.login()
	rec := r.write("POST", "/api/v1/learn/s1/apply", ``, ck, csrf)
	if rec.Code != 403 || code(t, rec) != "read_only" || r.fb.changes != 0 {
		t.Fatalf("%d %q changes=%d", rec.Code, code(t, rec), r.fb.changes)
	}
	var info uiapi.SessionInfo
	_ = json.Unmarshal(r.read("/api/v1/session", ck, csrf).Body.Bytes(), &info)
	if !info.ReadOnly || info.ChangesEnabled {
		t.Fatalf("session info %+v", info)
	}
	r.write("POST", "/api/v1/session/changes", `{"enabled":true}`, ck, csrf)
	if rec := r.write("POST", "/api/v1/learn/s1/apply", ``, ck, csrf); rec.Code != 200 {
		t.Fatalf("armed apply: %d %s", rec.Code, rec.Body)
	}
	r.write("POST", "/api/v1/session/changes", `{"enabled":false}`, ck, csrf)
	if rec := r.write("POST", "/api/v1/learn/s1/apply", ``, ck, csrf); rec.Code != 403 {
		t.Fatalf("disarmed apply: %d", rec.Code)
	}
}

func TestLaterIsAChange(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	const path = "/api/v1/needs-you/learn:s1/later"
	if rec := r.write("POST", path, `{"hours":2}`, ck, key); rec.Code != 403 || code(t, rec) != "read_only" || r.fb.changes != 0 {
		t.Fatalf("an unarmed session put an item off: %d %s", rec.Code, rec.Body)
	}
	r.write("POST", "/api/v1/session/changes", `{"enabled":true}`, ck, key)
	if rec := r.write("POST", path, `{"hours":2}`, ck, key); rec.Code != 200 || r.fb.changes != 1 {
		t.Fatalf("an armed session: %d %s", rec.Code, rec.Body)
	}
}

func TestBodyLimitsAndStrictJSON(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, csrf := r.login()
	big := `{"text":"` + strings.Repeat("a", 1<<21) + `"}`
	if rec := r.write("POST", "/api/v1/rules/validate", big, ck, csrf); rec.Code != 413 {
		t.Fatalf("big body: %d", rec.Code)
	}
	for _, body := range []string{`{"text":"x","extra":1}`, `{"text":"x"}{"text":"y"}`, `[1]`, `nonsense`} {
		if rec := r.write("POST", "/api/v1/rules/validate", body, ck, csrf); rec.Code != 400 {
			t.Errorf("%q answered %d", body, rec.Code)
		}
	}
	if rec := r.write("POST", "/api/v1/rules/validate", `{"text":"x"}`, ck, csrf); rec.Code != 200 || r.fb.draftSeen != "x" {
		t.Fatalf("a draft check: %d", rec.Code)
	}
}

func TestStaticFiles(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, csrf := r.login()
	ok := []string{"/css/tokens.css", "/main.js", "/index.js", "/components/button/button.js", "/tokens.manifest.json", "/favicon.svg"}
	for _, p := range ok {
		if rec := r.do(req{method: http.MethodGet, path: p, cookie: ck}); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if ct := r.do(req{method: http.MethodGet, path: "/favicon.svg", cookie: ck}).Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Errorf("favicon content type %q", ct)
	}
	notOK := []string{"/contract/api.v1.schema.json", "/embed.go", "/../go.mod", "/css/../contract/routes.json", "/css/", "/css", "/components/%2e%2e/contract/routes.json", "/contract/routes.json", "/api"}
	for _, p := range notOK {
		if rec := r.do(req{method: http.MethodGet, path: p, cookie: ck}); rec.Code == 200 && !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s was served: %d", p, rec.Code)
		}
	}
	page := r.do(req{method: http.MethodGet, path: "/", cookie: ck}).Body.String()
	if strings.Contains(page, csrf) || strings.Contains(page, "zaslon-csrf") {
		t.Error("the index carries the session key")
	}
	if !strings.Contains(page, `href="/theme.css"`) || strings.Index(page, "theme.css") > strings.Index(page, "</head>") {
		t.Error("the index does not carry the theme sheet in its head")
	}
	if strings.Contains(page, "<script>") || strings.Contains(page, "style=") {
		t.Error("the index holds inline script or style")
	}
	if rec := r.do(req{method: "POST", path: "/css/tokens.css", cookie: ck, hdr: map[string]string{"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin()}}); rec.Code == 200 {
		t.Error("a POST to a static file worked")
	}
	if rec := r.do(req{method: http.MethodGet, path: "/theme.css", cookie: ck}); !strings.Contains(rec.Body.String(), "--c-accent") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Errorf("theme.css: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestControlEndpoint(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	rec := r.do(req{method: "POST", path: "/_control/ticket", hdr: map[string]string{"X-Zaslon-Control": "wrong"}})
	if rec.Code != 401 {
		t.Fatalf("wrong secret: %d", rec.Code)
	}
	rec = r.do(req{method: "POST", path: "/_control/ticket", hdr: map[string]string{"X-Zaslon-Control": r.s.Secret()}})
	var reply ControlReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != 200 || !strings.Contains(reply.Link, "/?t=") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(reply.Link, r.s.Origin())}); got.Code != 303 {
		t.Fatalf("the fresh link did not work: %d", got.Code)
	}
	if rec := r.do(req{method: "POST", path: "/_control/ticket", host: "evil:1", hdr: map[string]string{"X-Zaslon-Control": r.s.Secret()}}); rec.Code != 421 {
		t.Fatalf("the control endpoint skipped the host check: %d", rec.Code)
	}
}

func TestIdleShutdown(t *testing.T) {
	t.Parallel()
	cfg, _ := DefaultConfig()
	fb := &fakeBackend{}
	s, err := New(Options{Config: cfg, Reads: fb, Writes: fb, Static: testStatic(), Idle: time.Second, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Listen(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.Port() < cfg.Network.PortMin || s.Port() > cfg.Network.PortMax {
		t.Fatalf("port %d outside the range", s.Port())
	}
	if !strings.HasPrefix(s.listener.Addr().String(), "127.0.0.1:") {
		t.Fatalf("bound %s", s.listener.Addr())
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the idle server did not stop")
	}
}

func TestLiveFeed(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	ctx, cancel := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/events?csrf="+key, nil)
	httpReq.RemoteAddr, httpReq.Host = "127.0.0.1:1", "127.0.0.1:"+strconv.Itoa(testPort)
	httpReq.AddCookie(ck)
	done := make(chan struct{})
	go func() { r.s.Handler().ServeHTTP(rec, httpReq); close(done) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	body := rec.Body.String()
	if !strings.Contains(body, "event: audit") || rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("%q %v", body, rec.Header())
	}
	if bad := r.do(req{method: http.MethodGet, path: "/api/v1/events?csrf=" + key, hdr: map[string]string{"Origin": "https://evil.example"}, cookie: ck}); bad.Code != 403 {
		t.Fatalf("the feed skipped the origin check: %d", bad.Code)
	}
}

// TestRoutesMatchContract checks both directions: every route of the contract
// is registered, and every registered route is in the contract.
func TestRoutesMatchContract(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c, err := uiapi.LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, rt := range c.Routes {
		p, _, _ := strings.Cut(rt.Path, "?")
		want[rt.Method+" "+p] = true
	}
	have := map[string]bool{}
	for _, p := range r.s.mux.patterns {
		if p != "/" {
			have[p] = true
		}
	}
	for k := range want {
		if !have[k] {
			t.Errorf("contract route %s is not registered", k)
		}
	}
	for k := range have {
		if !want[k] {
			t.Errorf("registered route %s is not in the contract", k)
		}
	}
}

// TestResponsesMatchSchema calls every route and validates the answer, and the
// request bodies the pages send, against the contract.
func TestResponsesMatchSchema(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c, _ := uiapi.LoadContract()
	ck, csrf := r.login()
	r.write("POST", "/api/v1/session/changes", `{"enabled":true}`, ck, csrf)
	bodies := map[string]string{
		"Arm": `{"enabled":true}`, "Snooze": `{"hours":2}`, "CreateRelease": `{"dir":"/work","for_seconds":3600,"subagents":false}`, "DismissRequest": `{"for_days":3}`,
		"RuleDraft": `{"text":"rules: []"}`, "RuleTryRequest": `{"text":"","command":"ls"}`, "ReplayDiffRequest": `{"text":""}`, "RuleFromEventRequest": `{"event":"7","verdict":"ask","scope":"user","width":"verb"}`, "QueryRequest": `{"sql":"select 1"}`,
		"PolicySave": `{"text":"","base_hash":"h"}`, "SettingsSave": `{"idle_timeout_minutes":10}`, "CreateApproval": `{"shape":"Bash ls","rule":"x","project":"/p","expires_seconds":3600}`,
		"PolicyRestore": `{"id":"v1"}`, "NotifySave": `{"channels":[],"routes":[],"quiet":{"enabled":false,"from":"","to":"","allow":[]},"rate_limit":{"max":10,"per_seconds":3600},"dedupe_seconds":600,"timeout_ms":5000,"base_hash":"h"}`,
		"NotifyTestRequest": `{"channel":"phone","digest":false}`,
		"TrustedHostCheck":  `{"pattern":"git.example.org"}`, "TrustedHostAdd": `{"pattern":"git.example.org","note":"","confirm":"git.example.org"}`,
		"TrustedHostRef": `{"pattern":"git.example.org"}`,
		"GrantCheck":     `{"under":"~/work","globs":["AGENTS.md"],"for_seconds":0,"forever":false}`, "GrantAdd": `{"under":"~/work","globs":["AGENTS.md"],"for_seconds":0,"forever":false,"confirm_forever":false,"confirm":""}`,
		"GrantExtend": `{"id":"abcdef0","add_seconds":3600}`, "GrantRef": `{"id":"abcdef0"}`, "TrustedHostNote": `{"pattern":"git.example.org","note":"x"}`, "ReleaseSession": `{"confirm":"release"}`,
	}
	for _, rt := range c.Routes {
		if rt.Path == "/api/v1/events" {
			continue
		}
		path, _, _ := strings.Cut(rt.Path, "?")
		path = strings.ReplaceAll(path, "{id}", "x1")
		body, ctype := bodies[rt.Request], "application/json"
		if path == "/api/v1/settings/logo" {
			body, ctype = "\x89PNG", "image/png"
		}
		if rt.Request != "" && body == "" {
			t.Errorf("%s %s: no test body for %s", rt.Method, rt.Path, rt.Request)
			continue
		}
		var rec *httptest.ResponseRecorder
		if rt.Method == http.MethodGet {
			rec = r.read(path, ck, csrf)
		} else {
			rec = r.do(req{method: rt.Method, path: path, body: body, cookie: ck, hdr: map[string]string{
				"X-Zaslon-CSRF": csrf, "Origin": r.s.Origin(), "Content-Type": ctype,
			}})
		}
		if rec.Code != 200 {
			t.Errorf("%s %s: %d %s", rt.Method, rt.Path, rec.Code, rec.Body)
			continue
		}
		if rt.Response == "" {
			if got := rec.Header().Get("Content-Type"); got != rt.ContentType {
				t.Errorf("%s %s: content type %q, want %q", rt.Method, rt.Path, got, rt.ContentType)
			}
		} else if problems, err := c.Validate(rt.Response, rec.Body.Bytes()); err != nil || len(problems) > 0 {
			t.Errorf("%s %s: %v %v", rt.Method, rt.Path, err, problems)
		}
		if rt.Request != "" && ctype == "application/json" {
			if problems, err := c.Validate(rt.Request, []byte(body)); err != nil || len(problems) > 0 {
				t.Errorf("%s %s: the test body does not match %s: %v %v", rt.Method, rt.Path, rt.Request, err, problems)
			}
		}
	}
	if r.fb.lastLogoType != "image/png" {
		t.Errorf("the logo reached the backend with %q", r.fb.lastLogoType)
	}
}

func TestErrorBodiesMatchSchema(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	c, _ := uiapi.LoadContract()
	for _, code := range uiapi.Codes() {
		rec := httptest.NewRecorder()
		r.s.writeErr(rec, uiapi.Fail(code, "m"))
		if problems, err := c.Validate("Error", rec.Body.Bytes()); err != nil || len(problems) > 0 {
			t.Errorf("%s: %v %v", code, err, problems)
		}
	}
	rec := httptest.NewRecorder()
	r.s.writeErr(rec, context.Canceled)
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "canceled") {
		t.Errorf("an unknown error leaked: %d %s", rec.Code, rec.Body)
	}
}

func TestBodyOfErrorIsJSON(t *testing.T) {
	t.Parallel()
	b, _ := json.Marshal(uiapi.Body(uiapi.Fail("not_found", "x")))
	if !bytes.Contains(b, []byte(`"code":"not_found"`)) {
		t.Fatal(string(b))
	}
}

// testStatic is a small front end with the shape of the embed: an index, folders
// of the pages, and the contract folder that must not be served.
func testStatic() fs.FS {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	return fstest.MapFS{
		"index.html":                  file("<!doctype html><html><head><title>t</title></head><body></body></html>"),
		"main.js":                     file("export {};"),
		"index.js":                    file("export {};"),
		"favicon.svg":                 file("<svg xmlns=\"http://www.w3.org/2000/svg\"/>"),
		"tokens.manifest.json":        file("{}"),
		"css/tokens.css":              file(":root{}"),
		"components/button/button.js": file("export {};"),
		"pages/x.js":                  file("export {};"),
		"api/api.js":                  file("export {};"),
		"contract/api.v1.schema.json": file("{}"),
		"contract/routes.json":        file("{}"),
	}
}
