# 0003: Conventional Commits, squash merge, release-please

Status: accepted, 2026-12-01.

## Context

A security tool needs a readable history, a trustworthy changelog and releases that do not depend on someone remembering a manual step.

## Decision

All commits and pull request titles follow Conventional Commits. Pull requests are squash-merged and the pull request title becomes the commit message, checked in CI and by a commit-msg hook. Releases are prepared by release-please from the commit history (SemVer, changelog, tags). Binaries are built by GoReleaser with build provenance attestations.

## Consequences

- A linear, readable history and an automatic changelog.
- Contributors learn the format once. `CONTRIBUTING.md` explains it.
- The history is only as good as the pull request titles, so CI checks them.
