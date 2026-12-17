// Package cmdsummary turns the text of a shell command into one short line
// that says what the command does, for the permission dialog of the host.
//
// The line is built from the shell analysis alone: the programs, their
// subcommands, the file paths and hosts they name, the inline scripts and the
// paths those scripts name. It calls no model and no network. It never guesses:
// what the analysis cannot see, such as what a script does with a path it
// builds at run time, is left out, and a command that cannot be parsed gets a
// neutral text.
//
// A summary is presentation only. It cannot change a verdict, and it works on
// text that the caller has already redacted. Whatever switches a check off
// (SKIP=hook, --no-verify, --force) is data in summary.yml, always comes first
// in its step and survives shortening.
package cmdsummary
