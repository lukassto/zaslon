package settings

import (
	"path/filepath"
)

// ValidateBinary checks that path is a hook binary the agent cannot swap:
// absolute, an executable regular file, not writable by group or others, in a
// directory that is not writable by group or others (a sticky directory such
// as /tmp does not help, the agent could still replace its own files), and
// not inside the project directory, where the agent can write. Symlinks are
// resolved first so a link into the project is caught.
func (m *Manager) ValidateBinary(path, projectDir string) error {
	c := &m.Config
	if !filepath.IsAbs(path) {
		return c.errorf("binary.not_absolute", nil, "path", Printable(path))
	}
	resolved, err := m.FS.EvalSymlinks(path)
	if err != nil {
		return c.errorf("err.plan", err, "path", Printable(path))
	}
	if err := m.checkModes(resolved); err != nil {
		return err
	}
	return m.checkOutsideProject(path, resolved, projectDir)
}

// checkModes checks the file and its directory.
func (m *Manager) checkModes(resolved string) error {
	c := &m.Config
	info, err := m.FS.Stat(resolved)
	if err != nil {
		return c.errorf("err.plan", err, "path", Printable(resolved))
	}
	if !info.Mode().IsRegular() {
		return c.errorf("binary.not_executable", nil, "path", Printable(resolved))
	}
	if !c.HasModeBits(m.GOOS) {
		// Access control lists decide on this platform, the mode bits are
		// synthetic. The executable test is the extension, see ModelessGOOS.
		if !c.IsExecutableName(resolved) {
			return c.errorf("binary.not_executable", nil, "path", Printable(resolved))
		}
		return nil
	}
	if info.Mode().Perm()&0o111 == 0 {
		return c.errorf("binary.not_executable", nil, "path", Printable(resolved))
	}
	if info.Mode().Perm()&0o022 != 0 {
		return c.errorf("binary.group_writable", nil, "path", Printable(resolved))
	}
	dirInfo, err := m.FS.Stat(filepath.Dir(resolved))
	if err != nil {
		return c.errorf("err.plan", err, "path", Printable(filepath.Dir(resolved)))
	}
	if dirInfo.Mode().Perm()&0o022 != 0 {
		return c.errorf("binary.dir_writable", nil, "path", Printable(resolved))
	}
	return nil
}

func (m *Manager) checkOutsideProject(path, resolved, projectDir string) error {
	if projectDir == "" {
		return nil
	}
	proj := projectDir
	if r, err := m.FS.EvalSymlinks(projectDir); err == nil {
		proj = r
	}
	if BinaryInside(resolved, proj) || BinaryInside(path, projectDir) {
		return m.Config.errorf("binary.in_project", nil, "path", Printable(resolved))
	}
	return nil
}
