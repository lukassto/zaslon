// Package secrets knows where credentials live and what they look like.
//
// It does two jobs for the policy layer. First, a catalogue of credential
// file paths (CredentialPath) and of commands whose output is a secret dump
// (SecretCommand), so that a policy can ask before an agent reads them.
// Second, a fast redactor (Redact) that replaces secret-shaped values in tool
// output with typed placeholders such as [REDACTED:aws-access-token], so a
// credential that slipped past the first job still does not enter the model's
// context.
//
// Design rules that every file in the package follows:
//
//   - Matched text never leaves the redactor. Findings carry rule ids and byte
//     offsets only, errors and panics never quote input, and tests build their
//     secret-shaped values from parts at run time.
//   - No network code. Whether a secret is live is never checked; detection is
//     static: prefix, length, entropy, key name and context.
//   - Precision first for generic rules. A value is redacted by a generic rule
//     only next to a credential-like key name, never because it merely looks
//     random, so hashes, UUIDs and lock file digests survive.
//   - Linear time. All patterns are RE2, structural scanners are single pass,
//     and every cap that could drop data redacts the remainder instead.
//
// # Layers
//
// Dependencies only point downwards:
//
//   - data (package data): the embedded YAML and JSON files, the source of
//     truth for every rule, catalogue entry, limit and word list.
//   - internal/spec: the schema of those files, strict decoding and validation.
//     It knows nothing about scanning.
//   - the engines in this package: the regex rule engine, the structural
//     scanners, the name classifier, the path matcher and the command matcher.
//     They are built from validated data and hold no package-level state.
//   - the facade: Redactor, built by New, plus the package-level functions
//     that are kept for existing callers.
//
// The operating system enters only through Options: a FileSystem for symlink
// resolution, an environment lookup and the platform name.
//
// The rules in data/rules_gen.json are generated from a pinned copy of the
// gitleaks rules (MIT licence, see third_party/gitleaks and the repository's
// THIRD_PARTY_NOTICES.md). Code from AGPL, GPL, SSPL or unlicensed projects is
// never copied or translated into this package.
package secrets

//go:generate go run ./internal/gen -in third_party/gitleaks/gitleaks.toml -version v8.30.1 -out data/rules_gen.json
