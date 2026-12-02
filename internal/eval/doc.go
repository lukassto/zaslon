// Package eval is the core of the evaluation harness: the case model, the
// Guard interface every evaluated guard implements, and the Runner that runs
// every case against a guard.
//
// A guard is anything that answers one question: what happens to this tool
// call? The harness records the verdict, the exact bytes the guard returned to
// the agent and the wall time of the answer. Everything else (corpus loading,
// statistics, result files, charts) is built on those three facts and lives in
// the sub-packages of this directory. Nothing in this tree imports another
// Zaslon package: the policy corpus is parsed from its JSON schema, and the
// real binary is driven through its command line, so the numbers describe what
// a user runs and not what the library could do.
//
// To evaluate another guard, implement [Guard] (or reuse the hookguard package
// when the guard speaks the Claude Code hook protocol), register a factory in
// the harness and add the guard to eval/config.yaml. Display names are
// configuration, so a third-party guard can appear as "Tool A".
package eval
