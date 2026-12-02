// Package cli is the command line of Zaslon. Each command is a small struct
// in its own file with injected dependencies and a Run method, and a tiny
// dispatcher (see [Run]) picks one by name. The package reads no environment,
// clock, file system or network by itself: everything arrives in [Env], which
// the composition root in cmd/zaslon fills with the real world and tests fill
// with fakes.
//
// All wording comes from the message catalog (internal/messages). Commands
// print usage on bad flags and exit 2.
//
// # Exit codes
//
// Every command returns [ExitOK] on success, [ExitFail] when it ran and found a
// problem and [ExitUsage] for bad flags or arguments. doctor uses its own
// 0, 1 and 2 scale, scan-text 10 and 11, see their files.
package cli
