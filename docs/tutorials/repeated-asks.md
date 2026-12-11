# Repeated asks

Approve an ask that keeps coming back for a limited time with `zaslon allow`, change or revoke the approval, and let `zaslon learn` suggest approvals from your own audit log.

An approval lowers one kind of ask to an allow, for one rule, one command shape, one project and a limited time. It never covers a deny. The full model is in [approvals](../reference/approvals.md).

## Before you start

Finish [tune a rule with monitor mode](tune-a-rule-with-monitor-mode.md), so that the policy holds the rule `user.make-deploy`. You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)) and `../fakehost.sh`.

`zaslon allow` and `zaslon learn --apply` change what the hook lets through, so they ask for a yes on the terminal. Run them yourself in a terminal outside an agent session. They refuse in an agent session, and standard input cannot answer the question.

## 1. Meet the ask

```sh
../fakehost.sh pre toolu_a0 "make deploy ENV=prod"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [user.make-deploy] make deploy ships the current tree to the live environment.\nIntent: deploy with make\nAllowed instead: Run make deploy -n to print the steps without running them."}}
```

Suppose you deploy to a throwaway environment many times today and want the prompt to go away for two hours.

## 2. Create an approval

`--command` takes a command that Zaslon asks about now. Zaslon stores its shape and the rule, never the command text. `--expires` sets the lifetime. The default is one hour, and the maximum is 24 hours.

```sh
zaslon allow --command 'make deploy ENV=prod' --expires 2h
```

```text
approval to create:
  scope:   rule user.make-deploy
  shape:   Bash make deploy <arg>
  project: /path/to/zaslon-tutorial/project
  expires: in 2h0m0s
This lowers an ask to an allow for this shape, rule and project until it expires. Create it? [y/N] 
y
approval e200e9ad created, expires 2026-12-09T22:38:56Z
```

Read the four lines before you type `y`. The shape has `<arg>` where `ENV=prod` was, so the approval covers every `make deploy` with one argument, in this project, until it expires. Your approval id and time differ.

```sh
zaslon allow list
```

```text
e200e9ad  until 2026-12-09T22:38:56Z  rule user.make-deploy  Bash make deploy <arg>  /path/to/zaslon-tutorial/project
```

## 3. See the approval work

```sh
../fakehost.sh pre toolu_a1 "make deploy ENV=prod"
echo "no output above: allowed"
```

```text
no output above: allowed
```

The audit entry keeps the original rule, the verdict `allow` and the approval id:

```sh
zaslon audit export --since 1h | grep -B7 -A1 "\"approval\"" | grep -e "\"verdict\"" -e "\"rule\"" -e "\"approval\""
```

```text
    "verdict": "allow",
    "rule": "user.make-deploy",
    "approval": "e200e9ad",
```

## 4. Check the scope

The shape decides what is covered. Another argument has the same shape. A command with no argument has a different one:

```sh
../fakehost.sh pre toolu_a2 "make deploy ENV=qa"
echo "no output above: allowed"
../fakehost.sh pre toolu_a3 "make deploy"
```

```text
no output above: allowed
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [user.make-deploy] make deploy ships the current tree to the live environment.\nIntent: deploy with make\nAllowed instead: Run make deploy -n to print the steps without running them."}}
```

So `ENV=prod` and `ENV=qa` share the approval, and a bare `make deploy` does not. An approval is as wide as its shape, see [command shapes](../reference/approvals.md#command-shapes).

An approval never covers a deny:

```sh
zaslon allow --command "git push --force origin main"
```

```text
zaslon: the command gets the verdict deny (git.force-push-protected), an approval only lowers an ask
```

The command exits with 1 and creates nothing. The [approvals reference](../reference/approvals.md#what-an-approval-never-does) adds the guard's own rules and any session that saw untrusted content. The last tutorial runs that second case: [untrusted content in practice](untrusted-content-in-practice.md).

## 5. Extend and revoke

Extend the approval when the work takes longer. The new lifetime counts from now:

```sh
zaslon allow extend e200e9ad --expires 3h
```

```text
approval e200e9ad will expire 3h0m0s from now
This lowers an ask to an allow for this shape, rule and project until it expires. Create it? [y/N] 
y
approval e200e9ad now expires 2026-12-09T23:38:59Z
```

Revoke it when you are done. Without a revoke, the approval ends at its expiry:

```sh
zaslon allow revoke e200e9ad
zaslon allow list
../fakehost.sh pre toolu_a4 "make deploy ENV=prod" | cut -c1-90
```

```text
approval e200e9ad revoked
no active approvals
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permission
```

`zaslon allow list --all` also shows expired approvals, and `zaslon allow prune` removes them. A different scope is possible too: `--pack` covers every rule of a pack, and `--remote` covers every clone of the project's git remote, see the [CLI reference](../reference/cli.md#allow).

## 6. Let `zaslon learn` look for routines

`zaslon learn` reads the audit log for asks that you let run again and again in the same project. An ask counts as let through when a PostToolUse entry has the same tool use id as the ask. Play five runs of the deploy: three now and two on the next day. First the three:

```sh
for i in 1 2 3; do
  ../fakehost.sh pre toolu_l$i "make deploy ENV=prod" >/dev/null
  ../fakehost.sh post toolu_l$i "make deploy ENV=prod"
done
zaslon learn
```

```text
no suggestions: no ask ran at least 3 times on 2 different days in one project
held back: user.make-deploy Bash make deploy <arg> in /path/to/zaslon-tutorial/project ran 3 time(s) on 1 day(s), fewer than 2 different days
Suggestions come from your own audit log. An agent can provoke repeated asks, so read the shape before you apply one. A run after an ask counts as your approval, which it is not when the host approves tool calls automatically.
```

`learn` holds the pattern back, and says why. It wants at least three runs on at least two different days within 30 days, so that one session cannot manufacture a routine. The numbers are in `internal/learn/data/learn.yaml`. The [CLI reference](../reference/cli.md#learn) adds that it also holds back guard rules and sessions that saw untrusted content, and never suggests them.

The next day, after two more runs of the same loop with the ids `toolu_l4` and `toolu_l5`, the picture changes:

```sh
zaslon learn
```

```text
50ec799e  user.make-deploy
  project: /path/to/zaslon-tutorial/project
  shape:   Bash make deploy <arg>
  why:     it asked and then ran 5 times on 2 different days (2026-12-09 to 2026-12-10) in this project.
           The suggested scope is exactly this rule, this shape and this project, for 1h0m0s.
  apply:   zaslon learn --apply 50ec799e
Suggestions come from your own audit log. An agent can provoke repeated asks, so read the shape before you apply one. A run after an ask counts as your approval, which it is not when the host approves tool calls automatically.
```

Every suggestion says why it was chosen. A suggestion is always the exact rule, never the whole pack, and Zaslon never applies one by itself. Read the shape and the day count, and remember what "ran after an ask" means: with a host that approves tool calls automatically, a run is no proof that you decided.

`--format allow-exact` prints the suggestions as `allow_exact` rules for the user policy instead:

```sh
zaslon learn --suggest --format allow-exact
```

```text
# Rules for the rules: list of your user policy. Read each one: an allow_exact rule applies in every project.
# 50ec799e user.make-deploy: no allow_exact form, the shape Bash make deploy <arg> stands for many commands. `zaslon learn --apply 50ec799e` creates an approval instead.
```

This shape stands for many commands, so it has no exact form and stays an approval. An `allow_exact` rule would apply in every project, while the evidence came from one.

## 7. Apply a suggestion

```sh
zaslon learn --apply 50ec799e
zaslon allow list
```

```text
approval to create:
  scope:   rule user.make-deploy
  shape:   Bash make deploy <arg>
  project: /path/to/zaslon-tutorial/project
  expires: in 1h0m0s
This lowers an ask to an allow for this shape, rule and project until it expires. Create it? [y/N] 
y
approval c28795d3 created, expires 2026-12-09T21:39:02Z
c28795d3  until 2026-12-09T21:39:02Z  rule user.make-deploy  Bash make deploy <arg>  /path/to/zaslon-tutorial/project
```

It is the same question and the same approval as with `zaslon allow`, with the lifetime of the suggestion. Keep this approval for the last tutorial.

## 8. Release a directory or a session

When you work in a scratch directory and want no asks at all for an afternoon, release the directory instead of approving one shape. Run it in your own terminal, outside the agent:

```sh
zaslon allow --dir ~/workspace/scratch --for 4h
```

The command shows what it covers and asks for a yes. Inside the directory, every ask is lowered to an allow until the time is up. A call counts as inside only when its working directory and every path it touches are inside, so a command that also reads `/etc` or follows a link out of the directory still asks.

To release one session instead, pass its id. Add `--subagents` when the subagents of that session should be covered too:

```sh
zaslon allow --session SESSION_ID --for 2h --subagents
```

`zaslon allow list` shows a release, and `zaslon allow revoke ID` ends it early. To see whether a release would lower a given ask, run `zaslon explain` with the same directory:

```sh
zaslon explain --cwd ~/workspace/scratch "git push --force origin main"
```

A release lasts at most 24 hours and cannot be extended. It never lowers a deny, a rule of the guard itself, a private key, cloud credential or secret rule, or a call of a session that saw untrusted content. An agent cannot create one. The details are in [approvals](../reference/approvals.md#releasing-a-directory-or-a-session).

## Next

- [Untrusted content in practice](untrusted-content-in-practice.md): why an approval stops applying after a web fetch.
- Why learning from asks can be provoked, and what limits it: [threat model](../explanation/threat-model.md#approvals-and-learning-can-be-provoked).
