<!-- The title must be a Conventional Commit, for example "feat(shell): ask on unparseable input". Keep every section; write "None" when it is empty. -->

## Summary

## Why

## What changed

## How it was tested

## Screenshots or output

## Breaking changes and migration

## Checklist

- [ ] The base branch is `next` and the title is a Conventional Commit
- [ ] Tests added or updated (golden cases for rules: match, no-match, benign twin)
- [ ] Parsing or scanning code has a fuzz target, crashers are kept in `testdata/fuzz`
- [ ] Comments still match the code
- [ ] No network code in the hot path, no secret text logged
- [ ] Docs updated in this pull request if behaviour changed (CLI reference, policy format, diagrams, the pages that describe it)
- [ ] Workflow, pre-commit or gitleaks edits are named above
- [ ] No secrets, no private or third-party content, and no internal names
