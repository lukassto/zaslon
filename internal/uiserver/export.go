package uiserver

import (
	"net/http"
)

// export streams the filtered range as JSON lines. A failure after the first
// line cannot change the status, so the index is asked to fail before it writes.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="zaslon-activity.jsonl"`)
	if err := s.opt.Reads.Export(r.Context(), w, queryOf(r)); err != nil {
		s.opt.Log("export_failed", "error_class", "export")
	}
}

// endGrace forgets the presence window of the session. Changes stay enabled,
// the next change asks for the proof again.
func (s *Server) endGrace(w http.ResponseWriter, r *http.Request) {
	sess := sessionOf(r)
	if sess.grace != nil {
		sess.grace.Set("", s.opt.Now())
	}
	out, err := s.info(r.Context(), sess)
	s.respond(w, out, err)
}
