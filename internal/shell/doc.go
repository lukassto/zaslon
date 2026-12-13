// Package shell turns a Bash command string into a structured Analysis that a
// policy engine can reason about, without running anything.
//
// # Use
//
// Build an [Analyzer] once with [New] and keep it, then call
// [Analyzer.Analyze] for every command line. The Analyzer is immutable and safe
// for concurrent use. [Analyze] is a one-call convenience that builds a default
// Analyzer on every call, which costs far more than the analysis.
//
// # Data
//
// Nothing the analysis knows about commands is written in Go. The limits, the
// wrapper and interpreter tables, the follower tables (which command name is
// a shell, ssh, docker and so on, and which options take an argument) and the
// text of every note are embedded YAML files under data/. They are decoded
// strictly and validated when New runs, so a typo is an error at start, not a
// silent gap. [Options] lets a caller override single [Limits].
//
// # Model
//
// The guard must decide on what bash will execute, not on the text the agent
// wrote. The analysis therefore parses the string into a syntax tree
// (mvdan.cc/sh/v3/syntax, Bash dialect), resolves statically whatever can be
// resolved, and marks everything else explicitly, so that the caller can ask
// instead of guessing:
//
//   - Quoting and escaping are normalised: r\m, 'r'm, "r"m, $'\x72m' and
//     $'rm' all give Name "rm". Brace expansion is expanded, with a cap.
//   - Variable assignments on the same line are tracked, including defaults
//     (${x:-rm}), substring and literal replacement, and field splitting of
//     the known value. Assignments inside conditionals, loops, functions,
//     subshells and pipeline elements are scoped, never trusted blindly.
//   - Command and process substitutions, subshells, groups, loops, case,
//     if and function bodies are walked. Every simple command inside them
//     lands in Analysis.Commands.
//   - Wrappers are peeled off and recorded in Command.Wrappers: sudo, doas,
//     env, nohup, time, timeout, nice, ionice, stdbuf, command, builtin, exec,
//     xargs, setsid, chroot, flock and busybox. Name is the command that
//     finally runs. The options of each wrapper, normalised, are recorded in
//     Command.WrapperOpts.
//   - Strings that a command executes are parsed again, up to eight levels:
//     bash -c, eval, trap, su -c, watch, ssh host '...', docker and podman
//     exec and run, kubectl exec, find -exec, and a script fed to a shell
//     through a heredoc or here-string. The commands found there carry the
//     wrapper chain that led to them.
//   - Interpreter one-liners (python -c, node -e, perl -e, ruby -e, php -r,
//     lua -e, osascript -e, awk programs) are recorded in Command.Interpreter
//     and Command.Code. The foreign code is not parsed. Command.CodeBlock
//     tells a heredoc body from a word of the command line, and
//     Command.CodeMasked holds the code without the text of string literals
//     and comments where a tokenizer for the language is sure of it.
//   - Pipelines keep their order, so a policy can see "curl, then sh" from
//     Name and Position even through wrappers such as "| sudo bash".
//
// # What is dynamic
//
// A command is Dynamic when its command word cannot be resolved (an unknown
// variable, command substitution, a glob, $IFS tricks), when the code it
// executes cannot be resolved (bash -c "$X", eval of a non-literal, a remote
// command with an expansion), when a redirect target is unknown, or when the
// command word hides whitespace or invisible characters. An unresolvable plain
// argument does not make the command Dynamic, it is listed in DynamicArgs, so
// the caller can treat "echo $HOME" and "rm -rf $HOME" differently.
//
// Analysis.Unparseable means a syntax error or a hit resource cap (input over
// 1 MiB, more than 2000 commands, nesting that is too deep, too much
// resolved text). Nothing else in the result can be trusted then, and Dynamic
// is set as well. Obscured means the text contains control, bidirectional or
// invisible characters.
//
// # Limits
//
// The analysis is static and local. It does not follow, and the caller must
// not assume it saw:
//
//   - aliases and shell functions defined outside the line (a function defined
//     on the line is walked, but a call only appears as a command by name);
//   - files that are sourced, scripts that are run, and anything that is read
//     from disk: "source x", "bash x.sh" are recorded, not opened;
//   - variables set outside the line (the environment, .bashrc): they are
//     unknown, so a command word that uses one is Dynamic;
//   - foreign languages: the code string of python -c is data;
//   - a script that reaches a shell through a pipe ("echo ... | sh"): the
//     pipeline shows the shell, the text of the script is in another command;
//   - options that make a tool run programs (git -c core.pager=..., rg --pre,
//     the dynamic loader ld.so): those are for the policy's rules;
//   - zsh-only syntax and bash features the parser rejects ($((a); (b)) is
//     read as arithmetic by the parser and fails): such input is Unparseable,
//     which makes the caller ask.
//
// An Analysis that is not Dynamic and not Unparseable says what bash will run
// for the parts above. It does not say the command is safe: that is the
// policy's job.
//
// Reason carries the text of a trailing "# reason: ..." comment. It is claimed
// by the agent and untrusted: it is stripped of control and invisible
// characters and capped, and the policy must never let it widen a permission.
//
// All work is bounded: the caps are [Limits] with defaults from data/limits.yml,
// a cap is never hit silently, and Analyze never panics. The result is
// deterministic.
package shell
