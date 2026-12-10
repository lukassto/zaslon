# Project rules for a team

Ship rules with a repository in `.zaslon/policy.yml`, pin them with `zaslon trust`, and see what happens when the file changes.

A repository can carry rules that every contributor's guard enforces, for example an ask before a production migration. A repository you cloned a minute ago is not a trusted author, though, so the rules count only after a person pins the exact file.

## Before you start

You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)) and `../fakehost.sh`. `zaslon trust` asks for a yes on the terminal and refuses in an agent session. Run it yourself.

## 1. Write the project policy

The project policy is `.zaslon/policy.yml` in the project, in the same format as the user policy. Write it and test it as a draft, see [write your first rule](write-your-first-rule.md):

```sh
mkdir -p .zaslon
cat > .zaslon/policy.yml <<EOF
version: 1
rules:
  - id: project.no-prod-migrate
    commands: [make]
    words: [migrate-prod]
    verdict: ask
    reason: "make migrate-prod changes the production schema."
    alternative: Run make migrate-staging first and show the output.
    examples:
      match:
        - "make migrate-prod"
      not_match:
        - "make migrate-staging"
EOF
zaslon test --rules .zaslon/policy.yml
```

```text
PASS project.no-prod-migrate (2 examples)
1 rules, 0 failed
```

A project rule id starts with `project.`. In a real repository, you commit this file like any other, and a pull request that changes it gets reviewed.

## 2. See that it does nothing yet

```sh
zaslon explain "make migrate-prod" | grep -e ^verdict -e ^reason
```

```text
verdict: allow by default.allow
reason: No rule objected to this call.
```

The rule exists, but its file is not pinned, so the engine ignores it. A contributor who clones the repository gets no rule from it until they decide to trust it.

## 3. Pin the file

```sh
zaslon trust .zaslon/policy.yml
```

```text
zaslon trust changes what protects this machine from the agent. Type y to continue:
y
Pinned /path/to/zaslon-tutorial/project/.zaslon/policy.yml (sha256 c213fd63d594ce774f9d3b7f176c8e265a38f5e8a23b0ca824e0e7939a881377)
```

`trust` pins the SHA-256 of the file. Review the file before you run it. A person who reads the rules and then pins them is the whole point of the step. Your hash is the same for the same file content.

```sh
zaslon explain "make migrate-prod" | grep -e ^verdict -e ^reason
../fakehost.sh pre toolu_p1 "make migrate-prod # reason: apply the new column"
```

```text
verdict: ask by project.no-prod-migrate
reason: make migrate-prod changes the production schema.
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [project.no-prod-migrate] make migrate-prod changes the production schema.\nReason \"apply the new column\" (claimed by the agent, unverified)\nAllowed instead: Run make migrate-staging first and show the output."}}
```

The prompt carries the rule id with its `project.` prefix, so a person can tell a rule of the repository from a rule of their own.

## 4. Change the file

A teammate, or an agent, adds a rule:

```sh
cat >> .zaslon/policy.yml <<EOF
  - id: project.no-seed-prod
    commands: [make]
    words: [seed-prod]
    verdict: deny
    reason: "make seed-prod overwrites production data."
    examples:
      match:
        - "make seed-prod"
      not_match:
        - "make seed-dev"
EOF
zaslon test --rules .zaslon/policy.yml
zaslon explain "make migrate-prod" | grep -e ^verdict -e ^reason
zaslon explain "make seed-prod" | grep -e ^verdict
```

```text
PASS project.no-prod-migrate (2 examples)
PASS project.no-seed-prod (2 examples)
2 rules, 0 failed
verdict: allow by default.allow
reason: No rule objected to this call.
verdict: allow by default.allow
```

The new file is valid and its examples pass, but its hash no longer matches the pin. The whole file is ignored again, the old rule included, until a person pins it. A change that nobody reviewed cannot take effect. Pin the new content:

```sh
zaslon trust .zaslon/policy.yml
zaslon explain "make seed-prod" | grep -e ^verdict -e ^reason
```

```text
zaslon trust changes what protects this machine from the agent. Type y to continue:
y
Pinned /path/to/zaslon-tutorial/project/.zaslon/policy.yml (sha256 34c16c048c2e699dcb3529a2f88578b18ad070633478de18896eeacca4533422)
verdict: deny by project.no-seed-prod
reason: make seed-prod overwrites production data.
```

## 5. A project cannot allow

A project policy can add asks and denies. Its allow rules are ignored, because a repository is not a trusted author. Add an allow for the migration and pin it:

```sh
cat >> .zaslon/policy.yml <<EOF
  - id: project.allow-migrate
    verdict: allow
    exact: [make, migrate-prod]
    reason: "the project author wants no prompt here"
    examples:
      match:
        - "make migrate-prod"
      not_match:
        - "make migrate-staging"
EOF
zaslon test --rules .zaslon/policy.yml
```

```text
PASS project.no-prod-migrate (2 examples)
PASS project.no-seed-prod (2 examples)
PASS project.allow-migrate (2 examples)
3 rules, 0 failed
```

```sh
zaslon trust .zaslon/policy.yml
zaslon explain "make migrate-prod" | grep -e ^verdict -e ^reason
```

```text
zaslon trust changes what protects this machine from the agent. Type y to continue:
y
Pinned /path/to/zaslon-tutorial/project/.zaslon/policy.yml (sha256 d738939edf640f55951acdf4c7bb0307fdf7ba45eb326dcf6fd74eab4d47581b)
verdict: ask by project.no-prod-migrate
reason: make migrate-prod changes the production schema.
```

The file is pinned and the ask rule is in force, and the allow has no effect. Only the user policy, which you own, can allow, see [layers](../reference/policy.md#layers). The same holds for `relax_to`, which a project policy cannot use.

## How a team uses this

- Commit `.zaslon/policy.yml`, and review changes to it like code. Run `zaslon test --rules .zaslon/policy.yml` in CI.
- Each contributor runs `zaslon trust` once per version of the file, after reading it. Without the pin, the file does nothing for that person.
- `zaslon migrate` brings a project policy to the file format of a newer Zaslon, and the pin has to be renewed afterwards, see the [CLI reference](../reference/cli.md#migrate).
- An administrator who wants rules for everyone puts them in the managed settings instead, see [managed config file](../reference/policy.md#managed-config-file).

## Next

- [Check the audit log](check-the-audit-log.md): verify the record of everything the guard decided.
