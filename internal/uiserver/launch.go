package uiserver

import (
	"net/http"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// launch trades the ticket in the query for a session cookie and sends the
// browser to the plain address, so the ticket never stays in the address bar,
// the history or a referrer. A wrong, used or expired ticket is a failure.
func (s *Server) launch(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.st.exchange(r.URL.Query().Get("t"))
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
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
