package doctor

import (
	"errors"
	"io/fs"
	"strings"
)

// kindFile marks an opaque source that is a file whose presence can be seen.
const kindFile = "file"

// opaqueSources checks the managed settings sources that Zaslon cannot
// read. Where such a source exists, hooks and the switches
// allowManagedHooksOnly and disableAllHooks in it are unknown, and that is a
// warning with the exact reason. Server-managed settings leave no trace on
// the machine, so they are named in the detail but never raise a warning.
func (h *hostChecks) opaqueSources() Result {
	h.load()
	problems := h.unreadableFiles()
	for _, o := range h.cfg.OpaqueSources[h.env.GOOS] {
		if msg := h.opaqueProblem(o); msg != "" {
			problems = append(problems, msg)
		}
	}
	if len(problems) == 0 {
		return Result{Status: OK, Detail: h.text("sources.ok.detail")}
	}
	return Result{
		Status: Warn, Detail: h.text("sources.warn.detail", "problems", strings.Join(problems, "; ")),
		Fix: h.text("sources.warn.fix"),
	}
}

// unreadableFiles lists the settings files and directories that exist but
// could not be read, with the error of the system.
func (h *hostChecks) unreadableFiles() []string {
	var out []string
	for _, s := range h.sources {
		if s.Err != nil {
			out = append(out, h.text("sources.read_error", "where", string(s.Scope)+" "+s.Path, "error", s.Err.Error()))
		}
	}
	return out
}

// opaqueProblem says why a source cannot be read. A file based source is
// looked for, the Windows registry cannot be asked at all.
func (h *hostChecks) opaqueProblem(o OpaqueSource) string {
	name := h.text("sources.name." + o.ID)
	if o.Kind != kindFile {
		return h.text("sources.unreadable", "name", name, "path", o.Path)
	}
	if _, err := h.env.FS.Stat(o.Path); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return h.text("sources.exists", "name", name, "path", o.Path)
	}
	return ""
}
