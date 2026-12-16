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

// login trades a ticket for a cookie and reads the CSRF token from the page.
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
	page := r.do(req{method: http.MethodGet, path: "/", cookie: ck})
	m := regexp.MustCompile(`name="zaslon-csrf" content="([0-9a-f]+)"`).FindStringSubmatch(page.Body.String())
	if m == nil {
		r.t.Fatalf("no CSRF meta tag in the page: %s", page.Body)
	}
	return ck, m[1]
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
		if rec.Code != 303 || rec.Header().Get("Location") != "/" {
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
		r.clk.add(61 * time.Second)
		if rec := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(link, r.s.Origin())}); rec.Code != 401 {
			t.Fatalf("an old ticket answered %d", rec.Code)
		}
	})
	t.Run("a refresh link lives 30 seconds", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		if r.RefreshTTLSeconds() != 30 || r.s.LaunchTTL() != time.Minute {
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
	t.Run("five wrong attempts lock the server", func(t *testing.T) {
		t.Parallel()
		r := newRig(t)
		for i := 0; i < 5; i++ {
			r.do(req{method: http.MethodGet, path: "/?t=wrong"})
		}
		if rec := r.do(req{method: http.MethodGet, path: "/"}); rec.Code != 429 {
			t.Fatalf("got %d", rec.Code)
		}
		link, _ := r.s.NewTicket(time.Minute)
		if rec := r.do(req{method: http.MethodGet, path: strings.TrimPrefix(link, r.s.Origin())}); rec.Code != 429 {
			t.Fatalf("a valid ticket worked while locked: %d", rec.Code)
		}
	})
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
	_ = json.Unmarshal(r.do(req{method: http.MethodGet, path: "/api/v1/session", cookie: ck}).Body.Bytes(), &info)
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
	ok := []string{"/css/tokens.css", "/main.js", "/index.js", "/components/button/button.js", "/tokens.manifest.json"}
	for _, p := range ok {
		if rec := r.do(req{method: http.MethodGet, path: p, cookie: ck}); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	notOK := []string{"/contract/api.v1.schema.json", "/embed.go", "/../go.mod", "/css/../contract/routes.json", "/css/", "/css", "/components/%2e%2e/contract/routes.json", "/contract/routes.json", "/api"}
	for _, p := range notOK {
		if rec := r.do(req{method: http.MethodGet, path: p, cookie: ck}); rec.Code == 200 && !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s was served: %d", p, rec.Code)
		}
	}
	page := r.do(req{method: http.MethodGet, path: "/", cookie: ck}).Body.String()
	if !strings.Contains(page, `<meta name="zaslon-csrf" content="`+csrf+`">`) || !strings.Contains(page, `href="/theme.css"`) || strings.Index(page, "zaslon-csrf") > strings.Index(page, "</head>") {
		t.Error("the index does not carry the session token and the theme sheet in its head")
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
	ck, _ := r.login()
	ctx, cancel := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	httpReq := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/events", nil)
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
	if bad := r.do(req{method: http.MethodGet, path: "/api/v1/events", hdr: map[string]string{"Origin": "https://evil.example"}, cookie: ck}); bad.Code != 403 {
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
		"RuleDraft": `{"text":"rules: []"}`, "RuleTryRequest": `{"text":"","command":"ls"}`, "ReplayDiffRequest": `{"text":""}`, "QueryRequest": `{"sql":"select 1"}`,
		"PolicySave": `{"text":"","base_hash":"h"}`, "SettingsSave": `{"idle_timeout_minutes":10}`, "CreateApproval": `{"shape":"Bash ls","rule":"x","project":"/p","expires_seconds":3600}`,
		"PolicyRestore": `{"id":"v1"}`, "NotifySave": `{"channels":[],"routes":[],"quiet":{"enabled":false,"from":"","to":"","allow":[]},"rate_limit":{"max":10,"per_seconds":3600},"dedupe_seconds":600,"timeout_ms":5000,"base_hash":"h"}`,
		"NotifyTestRequest": `{"channel":"phone"}`,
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
			rec = r.do(req{method: http.MethodGet, path: path, cookie: ck})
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
		"tokens.manifest.json":        file("{}"),
		"css/tokens.css":              file(":root{}"),
		"components/button/button.js": file("export {};"),
		"pages/x.js":                  file("export {};"),
		"api/api.js":                  file("export {};"),
		"contract/api.v1.schema.json": file("{}"),
		"contract/routes.json":        file("{}"),
	}
}
