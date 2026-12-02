// Package doctor runs read-only health checks of a Zaslon installation and
// renders the result for humans and machines.
//
// A Check is a small function over an injected environment (file system and
// command runner), so tests need neither a real home directory nor a real
// Claude Code. This package holds the check framework and the checks that
// need only the host layer: whether Claude Code will actually run the hook,
// and whether the hook binary can be tampered with.
package doctor
