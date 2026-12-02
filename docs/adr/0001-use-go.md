# 0001: Use Go

Status: accepted, 2026-12-01.

## Context

Agent hosts start one hook process per tool call, so cold start is part of every interaction. A quick measurement of an empty program on an Apple Silicon laptop gave roughly: Rust 2 ms, Go 3 ms, Node 21 ms, Python 18 ms, `uv run` 25 ms. The numbers are indicative, not a benchmark. Compiling many secret-detection regular expressions at start-up costs more in interpreted languages.

## Decision

Write Zaslon in Go as a single static binary. Use `mvdan.cc/sh` for shell parsing. Convert MIT-licensed secret-detection rules (such as those of gitleaks) at build time rather than at start-up. No network code in the hot path.

## Consequences

- Go's `regexp` package uses RE2 semantics with linear-time matching, which suits a redactor that runs on untrusted output.
- Contributors need Go. Tooling around the core (docs, scripts) may use other languages.
- Rust would start slightly faster. Go was chosen for the mature shell parser and the simple cross-compilation.
