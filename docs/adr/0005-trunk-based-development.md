# 0005: Trunk based development, no staging branch

Status: superseded by [0010](0010-next-branch.md), 2026-12-07. Accepted 2026-12-01. Builds on [0003](0003-conventional-commits-and-release-please.md) and [0004](0004-release-train.md).

## Context

A long-lived staging or develop branch promoted to main fights the tools this project uses. Squash merge gives a staging branch and main different histories even when their content matches, so promotion needs merge commits or constant reconciliation. release-please derives versions from the history on the release branch, and a second line of history makes that unreliable.

## Decision

- `main` is always releasable. Every change reaches it through a pull request with passing checks.
- Branches are short-lived. Pull requests are squash-merged, one commit per change.
- The weekly release pull request from [0004](0004-release-train.md) is the staging gate: it collects the week's changes, shows the changelog and the version, and a maintainer decides when to merge it.
- When a change needs wider testing before release, publish a pre-release tag (for example `v0.4.0-rc.1`) from `main` instead of keeping a branch.
- Unfinished work stays off by default (a disabled feature or an unreachable code path), not on a separate branch.

## Consequences

- One history, and release-please keeps working from it.
- `main` must never be left broken: a failing change is reverted first, fixed second.
- A hotfix is an ordinary pull request to `main` and, if needed, an off-train release.
