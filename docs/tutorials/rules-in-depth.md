# Rules in depth

Write a deny rule, an expiring allow, and two rules that change their verdict with the state of the repository, and use `zaslon explain` to see which rule fired.

The [first rule](write-your-first-rule.md) was an ask. This tutorial adds the other verdicts and the context conditions. All four rules go into one draft file, and `zaslon test` checks them before they take effect.

## Before you start

Finish [tune a rule with monitor mode](tune-a-rule-with-monitor-mode.md). You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)), `../fakehost.sh`, and the files `make-deploy.yml` and `npm-run.yml` from the earlier tutorials. The policy installed so far holds those two files.

## 1. Make a clean repository

Context rules look at the repository of the command. Make a second one that stays clean:

```sh
mkdir ../sandbox
git -C ../sandbox init -q
git -C ../sandbox -c user.name=tutorial -c user.email=tutorial@example.com commit -q --allow-empty -m init
test -z "$(git -C ../sandbox status --short)" && echo clean
```

```text
clean
```

## 2. Draft four rules

Write all four into one file. Each rule needs examples, and `zaslon test` runs them:

```sh
cat > deep-rules.yml <<EOF
version: 1
rules:
  - id: user.no-wipe
    commands: [make]
    words: [wipe]
    verdict: deny
    reason: "make wipe deletes the local data and the build cache."
    message: "make wipe is not for agent sessions."
    fix_suggestion: Run make clean to remove build output only.
    examples:
      match:
        - "make wipe"
      not_match:
        - "make clean"
  - id: user.allow-reset-hard
    verdict: allow
    exact: [git, reset, --hard]
    reason: "Throwaway checkout, discarding changes is fine."
    expires: "2027-06-30T00:00:00Z"
    examples:
      match:
        - "git reset --hard"
      not_match:
        - "git reset --hard HEAD~1"
  - id: user.release-dirty
    commands: [make]
    words: [release]
    verdict: ask
    reason: "make release with {count} uncommitted files would publish work nobody reviewed."
    context: {dirty_files: ">0"}
    escalate_to: deny
    context_only: true
    examples:
      match:
        - "make release"
      not_match:
        - "make build"
  - id: user.make-preview
    commands: [make]
    words: [preview]
    verdict: ask
    reason: "make preview publishes a preview build."
    context: {dirty_files: "0"}
    relax_to: allow
    examples:
      match:
        - "make preview"
      not_match:
        - "make test"
EOF
zaslon test --rules deep-rules.yml
```

```text
PASS user.no-wipe (2 examples)
PASS user.allow-reset-hard (2 examples)
PASS user.release-dirty (2 examples)
PASS user.make-preview (2 examples)
4 rules, 0 failed
```

Install them next to the two earlier rules. The `sed` commands drop the `version` and `rules` header lines of the pieces:

```sh
{ printf "version: 1\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; sed 1,2d deep-rules.yml; } > "$(dirname "$(zaslon config path)")/policy.yml"
zaslon doctor | grep "Policy loads"
```

```text
[ ok ] Policy loads: The built-in rules and the policy files load, preset balanced.
```

## 3. A deny with its own message

`user.no-wipe` uses `deny`, so no prompt appears. The agent reads the `message` and the `fix_suggestion` of the rule. `explain` shows every field:

```sh
zaslon explain "make wipe"
```

```text
shell analysis: 1 command(s), dynamic: false
  command make (wrappers: , arguments: 1)
rule user.no-wipe: matched, deny (make wipe deletes the local data and the build cache.)
600 rule steps did not match, --all lists them
verdict: deny by user.no-wipe
reason: make wipe deletes the local data and the build cache.
message: make wipe is not for agent sessions.
fix suggestion: Run make clean to remove build output only.
```

A line that starts with `rule` names a rule that matched. The `verdict:` line names the rule that decided. Here they are the same. Through the host helper, the call looks like this:

```sh
../fakehost.sh pre toolu_w1 "make wipe"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"zaslon: denied [user.no-wipe] make wipe is not for agent sessions.\nFix: Run make clean to remove build output only."}}
```

## 4. An allow for one exact command

Built-in rules ask before `git reset --hard`. `user.allow-reset-hard` allows exactly that argument vector and nothing else. Run this in the clean repository:

```sh
cd ../sandbox
zaslon explain "git reset --hard" | grep -e ^rule -e ^verdict
zaslon explain "git reset --hard HEAD~1" | grep -e ^verdict
cd ../project
```

```text
rule git.reset-hard: matched, ask (git reset with --hard throws away uncommitted work.)
rule user.allow-reset-hard: matched, allow (Throwaway checkout, discarding changes is fine.)
verdict: allow by user.allow-reset-hard
verdict: ask by git.reset-hard
```

Both rules matched in the first call, and the allow won. The second call has an extra argument, so the allow does not match and the built-in ask stands. A user allow never lowers a deny or a `locked` rule, see [allow rules](../reference/policy.md#allow-rules).

## 5. Let an allow expire

`expires` is a time after which the allow stops applying. Make a copy with a date in the past and install it:

```sh
sed "s/2027-06-30/2020-01-01/" deep-rules.yml > expired.yml
zaslon test --rules expired.yml
cp expired.yml "$(dirname "$(zaslon config path)")/policy.yml"
```

```text
PASS user.no-wipe (2 examples)
PASS user.allow-reset-hard (2 examples)
PASS user.release-dirty (2 examples)
PASS user.make-preview (2 examples)
4 rules, 0 failed
```

The file still loads and its examples still pass. The allow is no longer in force:

```sh
cd ../sandbox
zaslon explain "git reset --hard" | grep -e ^rule -e ^verdict
cd ../project
```

```text
rule git.reset-hard: matched, ask (git reset with --hard throws away uncommitted work.)
verdict: ask by git.reset-hard
```

Restore the good policy:

```sh
{ printf "version: 1\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; sed 1,2d deep-rules.yml; } > "$(dirname "$(zaslon config path)")/policy.yml"
rm expired.yml
```

Give every allow an expiry. An allow without one stays until someone removes it, and a rule file is easy to forget.

## 6. Escalate and relax with the state of the repository

The same command carries different risk in a different place, see [context conditions](../reference/policy.md#context-conditions). Two rules use the fact `dirty_files`, the number of changed and untracked files below the working directory:

- `user.release-dirty` has `escalate_to: deny` and `context_only: true`. It matches only when the tree is dirty, and then the verdict goes one step up, from ask to deny.
- `user.make-preview` has `relax_to: allow`. It is an ask that becomes an allow when the tree is clean.

In the clean repository:

```sh
cd ../sandbox
zaslon explain "make release" | grep -e ^verdict -e ^context
zaslon explain "make preview" | grep -e ^verdict -e ^context
cd ../project
```

```text
verdict: allow by default.allow
verdict: allow by user.make-preview
context fact dirty_files: 0 0
```

`make release` is allowed because `user.release-dirty` only fires in a dirty tree. `make preview` is relaxed from ask to allow. The `context fact` line shows the fact that decided. Now dirty the repository with one file:

```sh
cd ../sandbox
touch notes.txt
zaslon explain "make release"
zaslon explain "make preview" | grep -e ^verdict -e ^context
```

```text
shell analysis: 1 command(s), dynamic: false
  command make (wrappers: , arguments: 1)
rule user.release-dirty: matched, deny (make release with 1 uncommitted files would publish work nobody reviewed.)
600 rule steps did not match, --all lists them
verdict: deny by user.release-dirty
context fact dirty_files: 1 1
reason: make release with 1 uncommitted files would publish work nobody reviewed.
verdict: ask by user.make-preview
context fact dirty_files: 1 1
```

The release is denied, with the count of files in the reason through the `{count}` placeholder, and the preview is an ask again. The hook gives the same answer:

```sh
../fakehost.sh pre toolu_w2 "make release"
rm notes.txt
cd ../project
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"zaslon: denied [user.release-dirty] make release with 1 uncommitted files would publish work nobody reviewed.\nNo allowed alternative. Ask the human."}}
```

The reference lists the other facts: `branch_protected`, `ssh`, `root`, `kube_prod`, `cloud_prod` and `monorepo`. A fact that cannot be found counts as holding for an escalating rule and as not holding for a relaxing one, so a failed probe leans to the stricter verdict. A project policy cannot use `relax_to` at all.

## What keeps a rule honest

- A rule needs at least one `match` and one `not_match` example, and a failing example stops the file from loading. Write the `not_match` examples for the nearest command that should stay quiet: `make clean` next to `make wipe`.
- Run `zaslon test --rules FILE` on every change, and in CI for a shared file.
- Read `zaslon explain` for any command you are unsure about. It prints every rule that matched, which one decided, and the facts it used. `--all` adds the steps that did not match.

## Next

- [Look back with replay](look-back-with-replay.md): see what your rules would have done to past sessions before you enforce them.
