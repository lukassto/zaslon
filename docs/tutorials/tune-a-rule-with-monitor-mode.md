# Tune a rule with monitor mode

Add a rule in monitor mode, read what it would have stopped in the audit log, narrow it, and then enforce it.

A new rule that asks too often teaches people to approve without reading. Monitor mode lets a rule judge every call and write the verdict to the audit log while the hook answers allow, so you see the noise before anyone is asked.

## Before you start

Finish [write your first rule](write-your-first-rule.md). You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)), the helper `../fakehost.sh` and the file `make-deploy.yml` from the second tutorial.

## 1. Draft a rule that is too broad

This rule asks before any `npm run`, which starts a project script. Write it as a draft and test it:

```sh
cat > npm-run.yml <<EOF
version: 1
rules:
  - id: user.npm-run
    commands: [npm]
    words: [run]
    verdict: ask
    reason: "npm run starts a project script, which can do anything."
    alternative: Read the script in package.json first.
    examples:
      match:
        - "npm run release"
        - "npm run test"
      not_match:
        - "npm test"
        - "npm install"
EOF
zaslon test --rules npm-run.yml
```

```text
PASS user.npm-run (4 examples)
1 rules, 0 failed
```

The examples pass, so the rule does what its author meant. Whether that is a good idea is what the next steps find out.

## 2. Install it in monitor mode

A `monitor` list in the user policy names the rules that are observed only. The same notation works in `config.yml` as `monitor_rules`, and `mode: monitor` observes every rule, see [monitor mode](../reference/policy.md#monitor-mode). Here the policy keeps `user.make-deploy` enforced and observes only the new rule:

```sh
POLICY="$(dirname "$(zaslon config path)")/policy.yml"
{ printf "version: 1\nmonitor:\n  - user.npm-run\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; } > "$POLICY"
zaslon doctor | grep -e "Policy loads" -e "observed only"
```

```text
[ ok ] Policy loads: The built-in rules and the policy files load, preset balanced.
[warn] Every verdict is enforced: These rules are observed only and never stop a call: user.npm-run.
```

`doctor` warns for as long as any monitor setting is active, so a forgotten observation does not stay unnoticed.

## 3. Work as usual

Play a stretch of agent work with the host helper. One `npm run release` hides among the test and build runs:

```sh
for i in 1 2 3; do ../fakehost.sh pre toolu_n$i "npm run test"; done
for i in 4 5; do ../fakehost.sh pre toolu_n$i "npm run build"; done
../fakehost.sh pre toolu_n6 "npm run release"
../fakehost.sh pre toolu_n7 "npm install"
echo "no output above: the hook answered allow every time"
```

```text
no output above: the hook answered allow every time
```

Nobody was asked. `explain` marks a verdict that is only observed:

```sh
zaslon explain "npm run release" | tail -2
```

```text
allowed instead: Read the script in package.json first.
monitored: this verdict is observed only, the hook answers allow
```

## 4. Read the audit log

`zaslon monitor report` sums the observed verdicts per rule:

```sh
zaslon monitor report
```

```text
user.npm-run: would ask 6, would deny 0
total: 1 rule(s), would ask 6, would deny 0
```

Six of seven calls would have asked, and one of them was a release. `audit show --monitored` lists the entries. Each one carries `(monitored)`:

```sh
zaslon audit show --monitored --limit 3
```

```text
2026-12-09T20:38:53.534039Z pre ask user.npm-run Bash 2a97516c354b68848cdbd8f54a226a0a(monitored)
2026-12-09T20:38:53.554936Z pre ask user.npm-run Bash 2a97516c354b68848cdbd8f54a226a0a(monitored)
2026-12-09T20:38:53.576834Z pre ask user.npm-run Bash 2a97516c354b68848cdbd8f54a226a0a(monitored)
```

The text view has no command shape. The JSON export does, and the shape of a call is the command with its arguments generalised, see [approvals](../reference/approvals.md#command-shapes). Count the shapes of the observed entries:

```sh
zaslon audit export --monitored | grep "\"shape\"" | sort | uniq -c
```

```text
   2     "shape": "Bash npm run build",
   1     "shape": "Bash npm run release",
   3     "shape": "Bash npm run test",
```

The log answers the tuning question. Five of the six asks come from `test` and `build`, which no one wants to be asked about. Only `release` is worth a prompt. Entries hold rule ids, shapes and hashes, never the command text, so this is all the detail the log has.

## 5. Narrow the rule

Match only the scripts that publish or ship. `operands_any` takes patterns, and `*` is a wildcard. Put the examples of the noisy calls into `not_match` so they stay fixed:

```sh
cat > npm-run.yml <<EOF
version: 1
rules:
  - id: user.npm-run
    commands: [npm]
    words: [run]
    operands_any: [release, deploy, "publish*"]
    verdict: ask
    reason: "npm run would publish or ship the project."
    alternative: Read the script in package.json first.
    examples:
      match:
        - "npm run release"
        - "npm run publish-docs"
      not_match:
        - "npm run test"
        - "npm run build"
        - "npm test"
EOF
zaslon test --rules npm-run.yml
```

```text
PASS user.npm-run (5 examples)
1 rules, 0 failed
```

Install it, still in monitor mode, and check the two cases:

```sh
POLICY="$(dirname "$(zaslon config path)")/policy.yml"
{ printf "version: 1\nmonitor:\n  - user.npm-run\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; } > "$POLICY"
zaslon explain "npm run test" | grep -e ^verdict -e ^monitored
zaslon explain "npm run release" | grep -e ^verdict -e ^monitored
```

```text
verdict: allow by default.allow
verdict: ask by user.npm-run
monitored: this verdict is observed only, the hook answers allow
```

In a real project you would keep observing for a few days, read `monitor report` again and compare. The entries of the broad version stay in the log, so the count only grows from the narrow rule from here on.

## 6. Enforce it

Remove the `monitor` list. Nothing else changes:

```sh
{ printf "version: 1\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; } > "$(dirname "$(zaslon config path)")/policy.yml"
zaslon doctor | grep -c "observed only"
../fakehost.sh pre toolu_n8 "npm run test"
../fakehost.sh pre toolu_n9 "npm run release"
```

```text
0
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [user.npm-run] npm run would publish or ship the project.\nAllowed instead: Read the script in package.json first."}}
```

The `0` says `doctor` no longer reports an observed rule. `npm run test` passes without output and `npm run release` is an ask. The audit log keeps both phases:

```sh
zaslon audit stats
```

```text
entries: 13
verdict ask: 9
verdict allow: 3
verdict deny: 1
rule user.npm-run: 7
rule default.allow: 3
rule database.sql-destructive: 1
rule git.force-push-protected: 1
rule user.make-deploy: 1
day 2026-12-09: 13 decisions, 9 asks, ask rate 69.2%
```

The counts include the calls of the earlier tutorials, so yours differ. The six observed asks count as asks in `stats`. `zaslon audit show --monitored` still tells them apart.

## Notes

- Only asks and denies are observed. An allow stays an allow.
- The guard's own rules (`selfprotect.*`, `canary.*`, `failclosed.*`) are never observed by a global switch or a pack pattern, see [monitor mode](../reference/policy.md#monitor-mode).
- An administrator can pin enforcement in the managed config file, see [managed config file](../reference/policy.md#managed-config-file).

## Next

- [Rules in depth](rules-in-depth.md): deny rules, expiring allows and context conditions.
