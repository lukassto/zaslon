# 0009: The pipeline runs in two tiers

Status: accepted, 2026-12-07. Applies [0005](0005-trunk-based-development.md).

## Context

Every job on every pull request costs minutes and runner capacity, and most of the jobs cannot fail for a change to a Markdown file. The macOS and Windows runners are the slowest and the most expensive, and they matter most when code is about to reach `main`. A path filter on the trigger is not an answer: it leaves the required `gate` check waiting for a run that never starts.

## Decision

- The `ci` workflow runs on pull requests into `main` and `next`, weekly on Monday and by hand. It has no `push` trigger, because a push to `main` after a squash merge would repeat what the pull request already ran.
- The `changes` job decides the tier and always runs. Jobs are skipped inside the workflow with `if:`, never with `paths:` on the trigger.
- The full tier runs for a pull request into `main`, the weekly run and a manual run: tests on Linux, macOS and Windows, the installer tests, the end-to-end test in Docker, the licence notices, lint and the docs checks.
- The lean tier runs for a pull request into any other branch: the same jobs, with the platform tests on Linux only.
- A lean pull request that changes only prose (`docs/adr`, `docs/agents`, `docs/tutorials`, top-level files in `docs/`, the Markdown files in the repository root and the issue and pull request templates) runs the docs checks only. `docs/reference`, `docs/explanation` and `THIRD_PARTY_NOTICES.md` count as code, because Go tests and the notices check read them. A list of 3000 files or more counts as code.
- The release rehearsal runs when a pull request touches the release files, and on every run that is not a pull request.
- The `gate` job always reports and is the required check. It passes when each job succeeded or was skipped where the tier allows it. A job that had to run and was skipped, such as the macOS tests in the full tier, fails it.

## Consequences

- A lean pull request or a documentation change finishes sooner and uses fewer runners.
- A change that reaches `main` has run on all three platforms.
- A prose-only change cannot break a Go test, because the pages the tests read are not classed as prose.
- A manual run does not satisfy a required check. The release workflow starts the checks on the release pull request that way, see [0004](0004-release-train.md).
