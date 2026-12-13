package uiserver

import (
	"encoding/json"
	"net/http"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// ControlReply is the answer of the control endpoint.
type ControlReply struct {
	Link string `json:"link"`
}

// control gives a second `zaslon ui` a fresh link for this running server.
// The caller proves itself with the control secret from the instance file, a
// file that only the user can read. The Host and peer checks of the gate have
// run already. A wrong secret counts as a failed attempt.
func (s *Server) control(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.fail(w, uiapi.CodeBadRequest, "POST only")
		return
	}
	if !equal(r.Header.Get(s.opt.Config.Control.Header), s.secret) {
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
	_ = json.NewEncoder(w).Encode(ControlReply{Link: link})
}
