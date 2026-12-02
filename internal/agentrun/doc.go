// Package agentrun measures what a guard costs a real coding agent: tokens,
// turns, stops and retries of Claude Code runs in a throwaway sandbox. The
// subpackages are small and take everything from the outside world (process
// execution, clock, files) as parameters. Only scripts/agentrun wires them.
package agentrun
