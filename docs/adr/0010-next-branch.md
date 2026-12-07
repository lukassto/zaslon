# 0010: Pull requests go to `next`, `next` goes to `main`

Status: accepted, 2026-12-07. Supersedes [0005](0005-trunk-based-development.md). Builds on [0003](0003-conventional-commits-and-release-please.md) and [0009](0009-two-tier-ci.md).

## Context

A release that bundles many changes needs testing as a whole before it reaches `main`: the held-out evaluation, the upgrade tests and the release rehearsal all run on the combined state. Direct pull requests into `main` put every intermediate state on the branch that release-please reads.

## Decision

- Pull requests target `next` and are squash-merged, one Conventional Commit per change. The lean tier of [0009](0009-two-tier-ci.md) runs on them.
- `next` goes into `main` through one pull request with a merge commit. The full tier runs on it. A rebase merge is not used: it gives the commits new hashes, so `next` and `main` would diverge. A squash merge is not used either: it would collapse the changes into one commit and release-please could not count features.
- After a release, `next` is fast-forwarded to `main`.
- `main` takes only that pull request, the release pull request and a hotfix, each with a merge commit. A hotfix is merged back into `next` at once.
- The repository setting that deletes a branch on merge stays off, because it would delete `next`.

## Consequences

- `main` holds one squashed commit per change and a merge commit per promotion, and it changes only in tested states.
- A fault that arises only from the combination of changes shows up on the promotion pull request, not on the single ones.
- The rulesets of `main` (merge commits only) and `next` (squash only) enforce the rule.
