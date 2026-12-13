package uiserver

import (
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

func contentTypes() map[string]string {
	return map[string]string{
		".html": "text/html; charset=utf-8",
		".css":  "text/css; charset=utf-8",
		".js":   "text/javascript; charset=utf-8",
		".mjs":  "text/javascript; charset=utf-8",
		".json": "application/json",
		".svg":  "image/svg+xml",
		".png":  "image/png",
	}
}

// static serves the embedded front end. Only the configured folders and files
// are served, never a path with a dot segment, and the index gets the CSRF
// token of the session in its meta tag.
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.fail(w, uiapi.CodeBadRequest, "GET only")
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	switch name {
	case "", "index.html":
		s.serveIndex(w, r)
		return
	case "theme.css":
		s.serveTheme(w, r)
		return
	}
	if !s.servable(name) {
		s.fail(w, uiapi.CodeNotFound, "not found")
		return
	}
	data, err := fs.ReadFile(s.opt.Static, name)
	if err != nil {
		s.fail(w, uiapi.CodeNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", contentTypes()[path.Ext(name)])
	_, _ = w.Write(data) //nolint:gosec // G705: the bytes are embedded files of this program, not user input
}

// servable allows a clean relative path inside a configured folder, or one of
// the configured single files.
func (s *Server) servable(name string) bool {
	if !fs.ValidPath(name) || name != path.Clean(name) {
		return false
	}
	st := s.opt.Config.Static
	if slices.Contains(st.Files, name) {
		return true
	}
	first, _, found := strings.Cut(name, "/")
	return found && slices.Contains(st.Folders, first) && contentTypes()[path.Ext(name)] != ""
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.opt.Static, s.opt.Config.Static.Index)
	if err != nil {
		s.fail(w, uiapi.CodeInternal, "index missing")
		return
	}
	sess := sessionOf(r)
	page := strings.ReplaceAll(string(data), s.opt.Config.Static.CSRFPlaceholder, sess.csrf)
	w.Header().Set("Content-Type", contentTypes()[".html"])
	_, _ = w.Write([]byte(page))
}

func (s *Server) serveTheme(w http.ResponseWriter, r *http.Request) {
	css, err := s.opt.Reads.ThemeCSS(r.Context())
	if err != nil {
		s.writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", contentTypes()[".css"])
	_, _ = w.Write([]byte(css))
}
