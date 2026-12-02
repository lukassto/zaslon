# 0004: Weekly release train

Status: accepted, 2026-12-01. Extends [0003](0003-conventional-commits-and-release-please.md).

## Context

Releasing on every merge produces noisy versions, and users of a security tool want predictable, reviewed updates. Releasing rarely makes fixes wait.

## Decision

- One release train per week (Monday). release-please accumulates a single release pull request during the week, and a maintainer merges it on departure day.
- Releases stay human-approved. The train workflow only labels and pings, it never merges.
- Security fixes and bypasses of core rules are released off-train.
- SemVer. Before 1.0 a `feat` bumps minor and a breaking change also bumps minor. 1.0.0 is forced with `Release-As` when the roadmap gate is met.
- Hidden from the changelog: `refactor`, `test`, `build`, `ci`, `chore`.

## Consequences

- At most one minor bump per week. A fix can wait up to a week unless it is a security fix.
- Pull requests created with the default workflow token do not trigger other workflows, so the required checks would never run on the release pull request. The release workflow therefore prefers a dedicated token (`RELEASE_PLEASE_TOKEN`, a fine-grained token or app token) and falls back to the default token.
