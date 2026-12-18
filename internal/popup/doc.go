// Package popup is the macOS permission popup: a PermissionRequest hook that
// shows a native window, so a person can answer there instead of in the
// terminal or the editor. It never answers on a failure: no answer prints
// nothing and Claude Code asks as usual.
//
// The package wires the layers in the subpackages (look, text, conf, bashread,
// present, hosts, store, sound, window, guard, doctor) behind [App]. Everything that
// touches the world (clock, environment, streams, the osascript and afplay
// tools, the guard) is passed in, so tests need no window, no sound and no
// real home directory. There is no network code here.
package popup
