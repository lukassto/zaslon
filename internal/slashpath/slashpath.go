package slashpath

import (
	"path"
	"path/filepath"
	"strings"
)

// uncRoot is the first segment of a folded UNC path.
const uncRoot = "unc"

// Fold returns p in slash form when it is a Windows drive or UNC path, and p
// unchanged otherwise.
func Fold(p string) string {
	q := strings.TrimPrefix(strings.TrimPrefix(p, `\\?\`), `//?/`)
	switch {
	case hasDrive(q):
		return "/" + strings.ToLower(q[:1]) + "/" + strings.TrimLeft(strings.ReplaceAll(q[2:], `\`, "/"), "/")
	case q != p && strings.HasPrefix(q, `UNC\`):
		return "/" + uncRoot + "/" + strings.ReplaceAll(q[len(`UNC\`):], `\`, "/")
	case strings.HasPrefix(q, `\\`) || (strings.HasPrefix(q, "//") && strings.Contains(p, `\`)):
		rest := strings.TrimLeft(strings.ReplaceAll(strings.TrimPrefix(q, `UNC\`), `\`, "/"), "/")
		return "/" + uncRoot + "/" + rest
	}
	return p
}

// IsWindows reports whether p is a Windows drive or UNC path.
func IsWindows(p string) bool { return Fold(p) != p }

// Rooted reports whether p is absolute in slash form or a Windows drive or UNC path.
func Rooted(p string) bool { return strings.HasPrefix(p, "/") || IsWindows(p) }

// IsDriveRoot reports a first path segment that is a folded drive letter.
func IsDriveRoot(seg string) bool {
	return len(seg) == 1 && seg[0]|0x20 >= 'a' && seg[0]|0x20 <= 'z'
}

// hasDrive reports a leading drive letter followed by a colon and a separator
// (or nothing, for "C:").
func hasDrive(p string) bool {
	if len(p) < 2 || p[1] != ':' || !IsDriveRoot(p[:1]) {
		return false
	}
	return len(p) == 2 || p[2] == '\\' || p[2] == '/'
}

// Resolve makes p absolute against cwd and returns it cleaned in slash form.
// A leading "~" (or "~\" when home is a Windows path) stands for home. The
// second result says whether the path is a Windows path, in which case the
// result is the folded form. A relative p with an empty cwd stays relative. An
// empty p stays empty.
func Resolve(p, cwd, home string) (string, bool) {
	if p == "" {
		return "", false
	}
	p, win := expandHome(p, home)
	if f := Fold(p); f != p || win {
		return path.Clean(f), true
	}
	if strings.HasPrefix(p, "/") {
		return path.Clean(p), false
	}
	if cwd == "" {
		return path.Clean(filepath.ToSlash(p)), false
	}
	base := Fold(cwd)
	if base != cwd {
		return path.Clean(path.Join(base, strings.ReplaceAll(p, `\`, "/"))), true
	}
	return path.Clean(path.Join(cwd, filepath.ToSlash(p))), false
}

// expandHome replaces a leading "~" with home. The second result is true when
// the expansion produced a Windows path.
func expandHome(p, home string) (string, bool) {
	if home == "" {
		return p, false
	}
	hf := Fold(home)
	win := hf != home
	rest, ok := strings.CutPrefix(p, "~")
	switch {
	case !ok:
		return p, false
	case rest == "":
		return hf, win
	case rest[0] == '/' || (win && rest[0] == '\\'):
		return path.Join(hf, strings.ReplaceAll(rest, `\`, "/")), win
	}
	return p, false
}

// Inside reports whether p is dir or lies below it. Both must be rooted and
// are compared lexically after cleaning, so a relative path is never inside.
func Inside(p, dir string) bool {
	if dir == "" || !Rooted(p) || !Rooted(dir) {
		return false
	}
	fp, _ := Resolve(p, "", "")
	fd, _ := Resolve(dir, "", "")
	return fp == fd || strings.HasPrefix(fp, strings.TrimSuffix(fd, "/")+"/")
}

// Native turns a folded Windows path back into the native Windows form
// ("/c/Users/me" into `C:\Users\me`, "/unc/h/s/x" into `\\h\s\x`) and returns
// anything else unchanged. Callers use it on a Windows host only, where the
// file system does not understand the slash form.
func Native(p string) string {
	rest, ok := strings.CutPrefix(p, "/"+uncRoot+"/")
	if ok {
		return `\\` + strings.ReplaceAll(rest, "/", `\`)
	}
	if len(p) >= 3 && p[0] == '/' && IsDriveRoot(p[1:2]) && (len(p) == 3 || p[2] == '/') {
		return strings.ToUpper(p[1:2]) + `:\` + strings.ReplaceAll(strings.TrimPrefix(p[3:], "/"), "/", `\`)
	}
	return p
}
