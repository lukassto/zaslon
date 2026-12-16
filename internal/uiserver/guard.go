package uiserver

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

type ctxKey struct{}

// sessionOf returns the session the guard attached to the request.
func sessionOf(r *http.Request) *session {
	s, _ := r.Context().Value(ctxKey{}).(*session)
	return s
}

// hosts are the only Host header values the server answers to.
func (s *Server) hosts() []string {
	p := strconv.Itoa(s.port)
	return []string{"127.0.0.1:" + p, "localhost:" + p}
}

// origins are the only Origin header values the server accepts.
func (s *Server) origins() []string {
	hs := s.hosts()
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = "http://" + h
	}
	return out
}

// Handler is the whole server: one gate in front of every route, static files,
// the live feed and error pages included.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.gate)
}

// gate runs the checks in the order of cost and of what they reveal: peer, host,
// origin, then the ticket or the cookie and the key. Nothing before the cookie
// check tells a stranger more than a status code.
func (s *Server) gate(w http.ResponseWriter, r *http.Request) {
	start := s.opt.Now()
	rec := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	s.setHeaders(rec)
	defer func() { s.logRequest(r, rec.status, s.opt.Now().Sub(start)) }()
	switch {
	case !loopback(r.RemoteAddr):
		s.fail(rec, uiapi.CodeForbidden, "not a loopback peer")
	case !slices.Contains(s.hosts(), r.Host):
		s.fail(rec, uiapi.CodeHost, "unexpected host")
	case !s.originOK(r):
		s.fail(rec, uiapi.CodeOrigin, "unexpected origin")
	case r.URL.Path == s.opt.Config.Control.Path:
		s.control(rec, r)
	case r.URL.Path == "/" && r.URL.Query().Has("t"):
		s.launch(rec, r)
	default:
		s.authed(rec, r)
	}
}

// loopback says whether the peer address is a loopback address.
func loopback(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// originOK accepts a request without Origin (a plain navigation or a script) and
// a request whose Origin is the dashboard itself. Any other Origin fails, on
// reads too, so a page of another site cannot even read through the cookie.
func (s *Server) originOK(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "" || slices.Contains(s.origins(), o)
}

func (s *Server) setHeaders(w http.ResponseWriter) {
	h, hd := w.Header(), s.opt.Config.Headers
	h.Set("Content-Security-Policy", hd.CSP)
	h.Set("Referrer-Policy", hd.ReferrerPolicy)
	h.Set("Cross-Origin-Resource-Policy", hd.CORP)
	h.Set("X-Content-Type-Options", hd.ContentTypeOptions)
	h.Set("Cache-Control", hd.CacheControl)
}

// authed checks the cookie, then the session key of the API, then the rules for
// changes, then dispatches. A missing or stale cookie is not counted as a
// failed guess: the browser sends the cookie of an earlier run, and a cookie
// cannot be guessed.
func (s *Server) authed(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(s.opt.Config.Session.Cookie)
	if err != nil {
		s.fail(w, uiapi.CodeUnauthorized, "open the dashboard from the link of zaslon ui")
		return
	}
	sess, ok := s.st.lookup(c.Value)
	if !ok {
		s.fail(w, uiapi.CodeUnauthorized, "open the dashboard from the link of zaslon ui")
		return
	}
	if strings.HasPrefix(r.URL.Path, apiPrefix) && !equal(s.keyOf(r), sess.key) {
		s.fail(w, uiapi.CodeCSRF, "missing or wrong session key, open the dashboard from the link of zaslon ui")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if code, msg := s.changeProblem(r); code != "" {
			s.fail(w, code, msg)
			return
		}
	}
	if r.URL.Path != eventsPath {
		s.st.touch(sess)
	}
	r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess))
	s.mux.ServeHTTP(w, r)
}

const (
	apiPrefix  = "/api/v1/"
	eventsPath = "/api/v1/events"
	// keyHeader carries the session key on every API request. It also is the
	// anti-forgery token: a page of another site cannot set it.
	keyHeader = "X-Zaslon-CSRF"
	// keyParam is the same key for the live feed, because an EventSource cannot
	// set a header. The query string is never logged.
	keyParam = "csrf"
)

// keyOf reads the session key of a request: the header, and for the live feed
// only, the query parameter.
func (s *Server) keyOf(r *http.Request) string {
	if k := r.Header.Get(keyHeader); k != "" || r.URL.Path != eventsPath {
		return k
	}
	return r.URL.Query().Get(keyParam)
}

// changeProblem is the check every request that is not a read passes besides
// the session key: an Origin that is the dashboard (a missing Origin fails),
// Sec-Fetch-Site when the browser sends it, and a JSON body.
func (s *Server) changeProblem(r *http.Request) (code, msg string) {
	switch {
	case !slices.Contains(s.origins(), r.Header.Get("Origin")):
		return uiapi.CodeOrigin, "a change needs the Origin of the dashboard"
	case r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin":
		return uiapi.CodeOrigin, "a change must come from the dashboard page"
	case r.ContentLength != 0 && !bodyTypeOK(r):
		return uiapi.CodeBadRequest, "a change body must be application/json"
	}
	return "", ""
}

// fail writes the error body of a code with its status.
func (s *Server) fail(w http.ResponseWriter, code, msg string) {
	s.writeErr(w, uiapi.Fail(code, msg))
}

func (s *Server) writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(uiapi.HTTPStatus(err))
	_ = json.NewEncoder(w).Encode(uiapi.Body(err))
}

// logRequest records route, status and time. It never records the query
// string, because the launch ticket travels there.
func (s *Server) logRequest(r *http.Request, status int, d time.Duration) {
	s.opt.Log("request", "method", r.Method, "route", r.URL.Path, "status", status, "duration_ms", d.Milliseconds())
}

// statusWriter remembers the status for the log and passes Flush through, so
// the live feed still streams.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// bodyTypeOK accepts a JSON body, and for the logo upload the raw image types.
// A browser form cannot send either without a preflight.
func bodyTypeOK(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "application/json") {
		return true
	}
	return r.URL.Path == "/api/v1/settings/logo" && (strings.HasPrefix(ct, "image/svg+xml") || strings.HasPrefix(ct, "image/png"))
}
