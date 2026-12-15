# Write your first rule

Add a rule of your own to the user policy, check its examples with `zaslon test`, and see it in an ask prompt.

The rule asks before an agent runs `make deploy`. You write it in a draft file, test it, and only then put it where the hook reads it.

## Before you start

Finish [your first ask](first-ask.md) or repeat its [first step](first-ask.md#1-make-a-scratch-home-and-project) in a new terminal, so you are in `zaslon-tutorial/project` with the scratch `HOME`. The helper `../fakehost.sh` from [step 4](first-ask.md#4-play-the-host) must exist.

## 1. Check that nothing stops the command yet

```sh
zaslon explain "make deploy" | grep -e ^verdict -e ^reason
```

```text
verdict: allow by default.allow
reason: No rule objected to this call.
```

No built-in rule has an opinion on `make deploy`, so it is allowed. The rule you write now is the first one that does.

## 2. Draft the rule

A rule needs a stable `id` that starts with `user.`, a verdict, a `reason`, and examples. The matching fields describe the parsed command, not its text, see [matching an argv rule](../reference/policy.md#matching-an-argv-rule). Write the draft into the project directory, not yet into your policy:

```sh
cat > make-deploy.yml <<EOF
version: 1
rules:
  - id: user.make-deploy
    commands: [make]
    words: [deploy]
    flags_none: [-n, --dry-run]
    verdict: ask
    reason: "make deploy ships the current tree to the live environment."
    intent: "deploy with make"
    alternative: Run make deploy -n to print the steps without running them.
    examples:
      match:
        - "make deploy"
        - "make deploy ENV=prod"
      not_match:
        - "make build"
        - "make deploy --dry-run"
EOF
```

The fields in plain words:

- `commands` and `words` select `make` with the sub-command `deploy`.
- `flags_none` exempts a dry run, so `make deploy -n` and `make deploy --dry-run` stay allowed.
- `verdict: ask` makes a person decide. A project that wants no deploy at all by an agent would use `deny`.
- `reason`, `intent` and `alternative` are the text of the prompt, see the [rule fields](../reference/policy.md#a-rule).
- `examples` are lines that must match (`match`) and lines that must not (`not_match`). A rule needs at least one of each.

## 3. Test the draft

`zaslon test --rules` runs every example of every rule against the real engine, built-in rules included.

```sh
zaslon test --rules make-deploy.yml; echo "exit code: $?"
```

```text
PASS user.make-deploy (4 examples)
1 rules, 0 failed
exit code: 0
```

Now see what a failing example looks like. This copy claims that `make deploy` must not match:

```sh
sed "s/- \"make build\"/- \"make deploy\"/" make-deploy.yml > broken.yml
zaslon test --rules broken.yml; echo "exit code: $?"
rm broken.yml
```

```text
FAIL user.make-deploy (1 of 4 examples failed)
  not_match example matches: make deploy
1 rules, 1 failed
exit code: 1
```

The exit code is 1 when any example fails, so you can run `zaslon test --rules` in a pre-commit hook or in CI. A file that fails to load does not take effect: the hook then asks about every call until you fix it, see [layers](../reference/policy.md#layers).

## 4. Install the rule

The user policy is `policy.yml` next to `config.yml`. `zaslon config path` prints the place of `config.yml`, and the policy goes into the same directory.

```sh
mkdir -p "$(dirname "$(zaslon config path)")"
cp make-deploy.yml "$(dirname "$(zaslon config path)")/policy.yml"
zaslon doctor | grep "Policy loads"
```

```text
[ ok ] Policy loads: The built-in rules and the policy files load, preset balanced.
```

The directory depends on your operating system. On macOS it is below `Library/Application Support/zaslon` in your home.

## 5. See the rule in action

```sh
zaslon explain "make deploy ENV=prod"
```

```text
shell analysis: 1 command(s), dynamic: false
  command make (wrappers: , arguments: 2)
rule user.make-deploy: matched, ask (make deploy ships the current tree to the live environment.)
600 rule steps did not match, --all lists them
verdict: ask by user.make-deploy
intent: deploy with make
reason: make deploy ships the current tree to the live environment.
allowed instead: Run make deploy -n to print the steps without running them.
```

The exempt form is allowed again:

```sh
zaslon explain "make deploy -n" | grep -e ^verdict -e ^reason
```

```text
verdict: allow by default.allow
reason: No rule objected to this call.
```

## 6. See it in a prompt

Play the host with a deploy call and a `# reason:` comment, as in [step 4 of the first tutorial](first-ask.md#4-play-the-host):

```sh
../fakehost.sh pre toolu_10 "make deploy ENV=prod # reason: ship the fix"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [user.make-deploy] make deploy ships the current tree to the live environment.\nIntent: deploy with make\nReason \"ship the fix\" (claimed by the agent, unverified)\nAllowed instead: Run make deploy -n to print the steps without running them."}}
```

The prompt is built from your `reason`, `intent` and `alternative`. The audit log records the rule id:

```sh
zaslon audit show --limit 1
```

```text
2026-12-09T20:38:53.002639Z pre ask user.make-deploy Bash 2a97516c354b68848cdbd8f54a226a0a
```

## What a user rule cannot do

A user rule can add asks and denies, and it can allow an exact command that a built-in rule only asks about. It cannot lower a deny or a `locked` rule. A project can ship `.zaslon/policy.yml`, but only a pinned file counts and its allow rules are ignored, see [layers](../reference/policy.md#layers).

## Next

- [Tune a rule with monitor mode](tune-a-rule-with-monitor-mode.md): observe a new rule before it stops anything.
- All fields of a rule: [policy format](../reference/policy.md).
