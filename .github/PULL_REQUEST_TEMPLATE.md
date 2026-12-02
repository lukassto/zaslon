## What and why

<!-- The PR title must be a Conventional Commit, for example "feat(shell): ask on unparseable input". -->

## Checklist

- [ ] Tests added or updated (golden cases for rules: match, no-match, benign twin)
- [ ] Parsing or scanning code has a fuzz target, crashers are kept in `testdata/fuzz`
- [ ] Comments still match the code
- [ ] No network code in the hot path, no secret text logged
- [ ] Docs updated in this PR if behaviour changed (CLI reference, policy format, diagrams, the pages that describe it)
- [ ] Commits signed off (`git commit -s`)
