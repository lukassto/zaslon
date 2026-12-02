// Package try powers `zaslon try`: a safe way to see what Zaslon stops and
// what it lets through. It has two parts.
//
// The first part is a list of curated scenarios (data/scenarios.yml). A
// scenario names a corpus entry of the policy tests by id, so the command and
// the expected verdict have one source, or it carries a small inline call for
// the few cases the corpus does not have. [Run] hands each call to an
// [Evaluator] and compares the answer with the expectation. The package never
// executes a command and never touches a file for this part: the caller
// supplies an evaluator that asks the real policy engine in a fixed synthetic
// environment, see [Home], [Project] and [SyntheticFS].
//
// The second part is [Setup]: it builds a throw-away sandbox directory for a
// live test in a real agent session, with fake secrets, a local git remote and
// a prompt (TRY.md) for the agent. It refuses directories that could hold
// anything real, see [CheckTarget].
//
// The package knows no other package of this module, so the wording (headings,
// the TRY.md text) is passed in by internal/cli, which owns the message
// catalogue.
package try
