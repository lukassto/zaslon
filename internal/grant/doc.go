// Package grant holds scoped owner grants: a person lets the agent write a few
// kinds of repository files under one directory for a limited time, files that
// the guard asks or denies about otherwise because they can steer later
// sessions, for example AGENTS.md or .husky/pre-commit.
//
// A grant names path globs and a directory scope. A glob is matched against the
// path of a write relative to any directory below the scope. A grant only
// relaxes the rules that [Config.Rules] lists, and only for a write to a path
// it covers: every other rule still judges the call, and nothing that guards
// the guard itself, a secret or the network is ever on the list.
//
// The file is read as a whole and refused as a whole when anything in it does
// not check out, which leaves no grants. The package reads and writes files
// through a small interface and takes the time from its caller. It has no
// network code.
package grant
