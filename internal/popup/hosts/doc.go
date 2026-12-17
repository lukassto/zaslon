// Package hosts finds the app that runs Claude Code and prepares what the reminder
// may do for it: bring the app forward or open the waiting session. It decides
// everything in the hook, from the hook input and the hook's environment, and the
// window only runs the prepared argument lists after a click or key. There is no
// shell and no network code here, and every value that reaches an argument list is
// checked first.
package hosts
