package uiserver

import (
	"net/http"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// KeyFragment is the name of the fragment member that carries the session key
// from the ticket exchange to the page. The front end reads it once, keeps the
// key in sessionStorage and removes it from the address.
const KeyFragment = "zk"

// launch trades the ticket in the query for a session cookie and sends the
// browser to the plain address, so the ticket never stays in the address bar,
// the history or a referrer. The session key goes to the page in the fragment of
// that address: a fragment is never sent to a server, so the cookie, which the
// browser also sends to every other local port, is not enough to use the API.
// A wrong, used or expired ticket is a failure.
func (s *Server) launch(w http.ResponseWriter, r *http.Request) {
	sess, ok, limited := s.st.exchange(r.URL.Query().Get("t"))
	if limited {
		s.fail(w, uiapi.CodeRateLimited, "too many wrong tickets, wait a minute")
		return
	}
	if !ok {
		s.fail(w, uiapi.CodeUnauthorized, "the link is used up or too old, run zaslon ui again")
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: HttpOnly and SameSite=Strict are set, Secure cannot be, the server speaks plain HTTP on the loopback address only
		Name: s.opt.Config.Session.Cookie, Value: sess.id, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		// No Secure flag: the server speaks plain HTTP on the loopback address only.
		// No expiry: the cookie ends with the browser session, and the server ends on idle.
	})
	if s.opt.OnLaunch != nil {
		s.opt.OnLaunch()
	}
	w.Header().Set("Location", "/#"+KeyFragment+"="+sess.key)
	w.WriteHeader(http.StatusSeeOther)
}
