package uiserver

import (
	"net/http"
	"strconv"
)

// Headers that tell the page how much an export holds, so it can say so when
// the cap cut something off. The page reads them from the fetch response.
const (
	headerExportTotal     = "X-Zaslon-Export-Total"
	headerExportRows      = "X-Zaslon-Export-Rows"
	headerExportTruncated = "X-Zaslon-Export-Truncated"
)

// export streams every row the filters select, as JSON lines or CSV. It is a
// read: the route sits behind the same host and origin checks as the others.
// A failure after the first row cannot change the status, so everything that
// can fail up front (the filters, the format, the count) runs before it writes.
func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	job, err := s.opt.Reads.Export(withLang(r.Context(), r), queryOf(r))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", job.ContentType)
	h.Set("Content-Disposition", `attachment; filename="`+job.Filename+`"`)
	h.Set("Cache-Control", "no-store")
	h.Set(headerExportTotal, strconv.Itoa(job.Total))
	h.Set(headerExportRows, strconv.Itoa(job.Rows))
	h.Set(headerExportTruncated, strconv.FormatBool(job.Truncated))
	if err := job.Write(r.Context(), w); err != nil {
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
