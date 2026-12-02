package doctor

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/settings"
)

// binaryFindings collects what is wrong with the files around one binary.
type binaryFindings struct {
	problems []string
	status   Status
}

func (b *binaryFindings) raise(s Status, msg string) {
	b.problems = append(b.problems, msg)
	if s == Fail || b.status == OK {
		b.status = s
	}
}

func (h *hostChecks) binary() Result {
	h.load()
	var paths []string
	for _, r := range h.an.Active {
		if !contains(paths, r.Binary) {
			paths = append(paths, r.Binary)
		}
	}
	if len(paths) == 0 {
		return h.noHook()
	}
	b := binaryFindings{status: OK}
	for _, p := range paths {
		h.checkBinary(&b, p)
	}
	if len(b.problems) == 0 {
		detail := h.text("binary.ok.detail", "paths", strings.Join(paths, ", "))
		if !h.st.HasModeBits(h.env.GOOS) {
			detail += h.text("binary.modeless.note")
		}
		return Result{Status: OK, Detail: detail}
	}
	return Result{Status: b.status, Detail: h.text("binary.problems.detail", "problems", strings.Join(b.problems, "; ")), Fix: h.text("binary.fix")}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// checkBinary looks at one binary: whether it exists and who can replace it.
func (h *hostChecks) checkBinary(b *binaryFindings, p string) {
	if !filepath.IsAbs(p) {
		b.raise(Fail, h.text("binary.relative", "path", p))
		return
	}
	info, err := h.env.FS.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b.raise(Fail, h.text("binary.missing", "path", p))
		return
	case err != nil:
		b.raise(Fail, h.text("binary.unchecked", "path", p, "error", err.Error()))
		return
	case !info.Mode().IsRegular() || !h.executable(p, info.Mode()):
		b.raise(Fail, h.text("binary.not_exec", "path", p))
		return
	}
	if !h.st.HasModeBits(h.env.GOOS) {
		// The mode bits are synthetic here, so there is nothing to warn about.
		// The note in the OK detail says what was not checked.
		if settings.BinaryInside(filepath.Clean(p), h.env.ProjectDir) {
			b.raise(Fail, h.text("binary.in_project", "path", p))
		}
		return
	}
	h.checkWritable(b, info.Mode().Perm(), p, "binary.world_writable", "binary.group_writable")
	if dir, err := h.env.FS.Stat(filepath.Dir(p)); err == nil {
		h.checkWritable(b, dir.Mode().Perm(), p, "binary.dir_world", "binary.dir_group")
	}
	if settings.BinaryInside(filepath.Clean(p), h.env.ProjectDir) {
		b.raise(Fail, h.text("binary.in_project", "path", p))
	}
}

// checkWritable raises a failure for a world-writable mode and a warning for
// a group-writable one.
func (h *hostChecks) checkWritable(b *binaryFindings, perm fs.FileMode, path, worldID, groupID string) {
	switch bits := uint32(perm); {
	case bits&uint32(h.cfg.Host.ModeWorldWrite) != 0:
		b.raise(Fail, h.text(worldID, "path", path))
	case bits&uint32(h.cfg.Host.ModeGroupWrite) != 0:
		b.raise(Warn, h.text(groupID, "path", path))
	}
}

// executable tells whether the file can run: by mode bits where they mean
// something, by extension elsewhere.
func (h *hostChecks) executable(p string, mode fs.FileMode) bool {
	if !h.st.HasModeBits(h.env.GOOS) {
		return h.st.IsExecutableName(p)
	}
	return uint32(mode.Perm())&uint32(h.cfg.Host.ModeExec) != 0
}
