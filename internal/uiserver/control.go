package uiserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// ControlReply is the answer of the control endpoint. Proof is the hex
// HMAC-SHA256, keyed with the control secret, over the nonce of the request, a
// newline and the link.
type ControlReply struct {
	Link  string `json:"link"`
	Proof string `json:"proof"`
}

// controlProof is the proof a reply carries for a nonce.
func controlProof(secret, nonce, link string) string {
	m := hmac.New(sha256.New, []byte(secret))
	_, _ = m.Write([]byte(nonce + "\n" + link))
	return hex.EncodeToString(m.Sum(nil))
}

// control gives a second `zaslon ui` a fresh link for this running server.
// The caller proves itself with the control secret from the instance file, a
// file that only the user can read. The Host and peer checks of the gate have
// run already. A wrong secret counts as a failed guess, and while too many
// guesses are recent a wrong secret is refused without more work. The right
// secret always works.
func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.fail(w, uiapi.CodeBadRequest, "POST only")
		return
	}
	if !equal(r.Header.Get(s.opt.Config.Control.Header), s.secret) {
		if s.st.throttled() {
			s.fail(w, uiapi.CodeRateLimited, "too many wrong secrets, wait a minute")
			return
		}
		s.st.fail()
		s.fail(w, uiapi.CodeUnauthorized, "wrong control secret")
		return
	}
	link, err := s.NewTicket(s.RefreshTTL())
	if err != nil {
		s.writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	nonce := r.Header.Get(s.opt.Config.Control.NonceHeader)
	_ = json.NewEncoder(w).Encode(ControlReply{Link: link, Proof: controlProof(s.secret, nonce, link)})
}
