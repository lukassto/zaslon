package uiserver

import (
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// LinkFile is a file only the user can read that sends a browser to the launch
// link. The browser gets the path of the file, not the link, so the ticket is
// not on any command line that another process could list.
type LinkFile struct {
	dir  string
	path string
}

// WriteLinkFile makes the file in a new private directory.
func WriteLinkFile(prefix, link string) (*LinkFile, error) {
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		return nil, fmt.Errorf("uiserver: link directory: %w", err)
	}
	// MkdirTemp makes 0700 already, the explicit mode keeps it true should a
	// umask or a platform differ.
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // G302: a directory needs the execute bit, and 0700 is the strictest mode that works
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("uiserver: link directory: %w", err)
	}
	p := filepath.Join(dir, "open.html")
	page := `<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=` + html.EscapeString(link) + `">` + "\n"
	if err := os.WriteFile(p, []byte(page), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("uiserver: link file: %w", err)
	}
	return &LinkFile{dir: dir, path: p}, nil
}

// Path is the file to open.
func (l *LinkFile) Path() string { return l.path }

// Remove deletes the file and its directory.
func (l *LinkFile) Remove() {
	if l != nil {
		_ = os.RemoveAll(l.dir)
	}
}

// OpenBrowser hands a file to the default browser: `open` on macOS, `xdg-open`
// on Linux only when a display is available, `rundll32` on Windows. It reports
// false when nothing was started, for a headless machine or an SSH session.
func OpenBrowser(ctx context.Context, path string, getenv func(string) string) bool {
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{path}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", path}
	default:
		if getenv("DISPLAY") == "" && getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
		name, args = "xdg-open", []string{path}
	}
	if getenv("SSH_CONNECTION") != "" || getenv("SSH_TTY") != "" {
		return false
	}
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: one of three fixed names, the argument is our own private file
	return cmd.Start() == nil
}
