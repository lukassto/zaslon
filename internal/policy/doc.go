// Package policy turns a normalised tool call and the session's trust state
// into a verdict: allow, ask or deny. The strictest verdict of all rules wins,
// and anything the guard cannot understand ends at ask, never at allow.
//
// # Layers
//
// The package has four layers that only point downwards:
//
//   - Data: embedded YAML under data/ and packs/ holds every list, glob,
//     threshold, message and rule. Go code holds logic only.
//   - Matchers: small types that test one aspect of a unit (command names,
//     flags, operands, hosts, paths, target classes, wrappers).
//   - Rules: a registry maps a rule kind to a constructor. A rule reads its
//     data from a [RuleSpec] and returns an [Outcome] for one unit.
//   - Engine: [New] wires the registry, the packs and the policy files;
//     [Engine.Evaluate] and [Engine.Explain] split a call into units, run the
//     rules, apply user allows, taint gating and the strictest-wins reduction.
//
// A unit is the smallest thing a rule judges: one simple command of a shell
// line, one file path a tool reads or writes, one URL, or the shell line as a
// whole (for pipelines and unparseable input). Rules never see raw command
// text, only the structure of [shell.Analysis].
//
// # Format choice: YAML
//
// Rule packs and policy files are YAML decoded with unknown keys rejected
// (go.yaml.in/yaml/v3, MIT and Apache-2.0). YAML was chosen over TOML and JSON
// because rules are long lists of short strings with a text and examples next
// to them: comments, multi-line text and compact lists matter more than
// strict typing, and a typo in a key is still an error because of
// KnownFields. A policy file is plain data, never code.
//
// # Layering of policy
//
// Built-in packs are the base. A user policy may add rules of any verdict
// (an allow must name one exact argument vector) and tightens everything it
// adds. A project policy is untrusted until its SHA-256 is pinned by a person
// for its path (see [TrustStore]): an unpinned, changed or invalid project
// policy is ignored and the reason is part of every Trace. A project policy can
// only ask or deny. A rule of a policy file may be limited to directory trees
// (applies_in and not_applies_in), which narrows that rule only. No policy file
// can lower a deny, a locked rule or the self-protection rules.
//
// # Injected dependencies
//
// The package reads no environment, clock or file system by itself. [Options]
// carries a [FileSystem], an environment lookup, a clock and a [TrustStore].
//
// # Fail closed
//
// Unparseable or obscured shell input, an unresolvable command word, code
// that cannot be resolved, oversize input and an inconsistent taint state all
// give at least ask.
package policy
