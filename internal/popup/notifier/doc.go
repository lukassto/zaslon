// Package notifier builds and uses "Zaslon.app", a tiny helper application that
// posts the popup's side notifications with the Zaslon icon.
//
// macOS shows a notification with the icon of the application that posted it.
// `osascript -e 'display notification'` is posted by Script Editor, so the banner
// carries its icon. The helper is an AppleScript applet compiled on the person's
// own Mac by /usr/bin/osacompile, given its own bundle identifier and the icon, and
// signed ad hoc with /usr/bin/codesign. No Developer ID and no notarization are
// involved, because nothing is distributed: the bundle never leaves the machine
// that built it. The applet runs once per notification and quits; it is no daemon,
// no login item and no network code.
//
// Installing it is a command the person runs ([Install]). When the bundle is
// missing or a launch fails, the caller falls back to the plain osascript
// notification, so the popup never depends on the helper.
package notifier
