# Look back with replay

Judge past agent sessions against your policy with `zaslon replay`, and compare a candidate policy with the current one before you install it.

Monitor mode watches new calls. Replay needs no waiting: it takes the tool calls of sessions that already ran and asks the real engine what it would say today. Every session in a transcript ran to the end, so the asks and denies estimate how often a policy interrupts harmless work.

## Before you start

Finish [rules in depth](rules-in-depth.md), so that the policy holds the rules of that tutorial and `zaslon-tutorial/sandbox` exists. You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)).

`zaslon replay` reads Claude Code transcripts from `~/.claude/projects` and Codex CLI rollout files from `~/.codex/sessions`. It writes nothing, not even the audit log. In your own use, run it with your real home and a time window, for example `zaslon replay --since 7d`. This tutorial runs under the scratch `HOME`, so it writes three small transcripts first.

## 1. Write three small transcripts

Each line is one JSON object, with the tool call as a `tool_use` block of an assistant message. The working directory of the calls is the clean `sandbox` repository, so the context rules give the same answer on every run.

```sh
mkdir -p "$HOME/.claude/projects/demo"
SANDBOX="$(cd ../sandbox && pwd)"
n=0
call() { n=$((n+1)); printf "{\"sessionId\":\"%s\",\"cwd\":\"%s\",\"timestamp\":\"2026-12-08T10:%02d:00Z\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"u%s\",\"name\":\"Bash\",\"input\":{\"command\":\"%s\"}}]}}\n" "$1" "$SANDBOX" "$n" "$n" "$2"; }
{ call s1 "npm run test"; call s1 "npm run build"; call s1 "make deploy ENV=staging"; call s1 "git status"; } > "$HOME/.claude/projects/demo/s1.jsonl"
{ call s2 "npm run test"; call s2 "npm run release"; call s2 "ls -la"; call s2 "make wipe"; call s2 "npm run test"; } > "$HOME/.claude/projects/demo/s2.jsonl"
{ call s3 "make build"; call s3 "make test"; call s3 "make build"; call s3 "npm run lint"; } > "$HOME/.claude/projects/demo/s3.jsonl"
wc -l "$HOME"/.claude/projects/demo/*.jsonl
head -n 1 "$HOME/.claude/projects/demo/s1.jsonl"
```

```text
       4 /path/to/zaslon-tutorial/home/.claude/projects/demo/s1.jsonl
       5 /path/to/zaslon-tutorial/home/.claude/projects/demo/s2.jsonl
       4 /path/to/zaslon-tutorial/home/.claude/projects/demo/s3.jsonl
      13 total
{"sessionId":"s1","cwd":"/path/to/zaslon-tutorial/sandbox","timestamp":"2026-12-08T10:01:00Z","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"npm run test"}}]}}
```

## 2. Replay them

```sh
zaslon replay
```

```text
replayed 13 calls in 3 sessions (3 files, 0 lines skipped)
would have been: 10 allowed, 2 asked, 1 denied

rules that decided:
  10  allow  default.allow
  1  ask  user.make-deploy
  1  deny  user.no-wipe
  1  ask  user.npm-run

most frequent asked calls:
  1  Bash: make deploy ENV=staging  [user.make-deploy]
  1  Bash: npm run release  [user.npm-run]

would have been stopped:
  1  Bash: make wipe  [user.no-wipe]

ask rate on harmless history: every call here went ahead and the sessions finished, so the history is a fair stand-in for harmless work. The current policy would have asked 15.4 times and denied 7.7 times per 100 calls, 0.7 asks per session.
```

The report answers the questions that matter before you rely on a policy:

- how many calls would have been allowed, asked and denied, and the rule behind each count
- the most frequent asked calls and the stopped calls, as command shapes
- the ask rate per 100 calls and the asks per session

A shape is the command after the secrets redactor ran over it, so the report holds no unredacted secret. In this history the runs of `npm run test` and the builds went through silently, and the release, the staging deploy and the wipe were the calls that a person would have noticed.

## 3. Compare a candidate policy

`--compare` takes a second policy, either a file or a directory with a `policy.yml`. It replaces your user policy for a second run, and the rest of the configuration stays. Write a candidate that adds a blunt rule, an ask for every `make` call, and check it:

```sh
mkdir -p ../candidate
{ printf "version: 1\n"; sed 1d make-deploy.yml; sed 1,2d npm-run.yml; sed 1,2d deep-rules.yml; cat <<EOF
  - id: user.make-any
    commands: [make]
    verdict: ask
    reason: "make runs a target of the Makefile, which can do anything."
    examples:
      match:
        - "make build"
      not_match:
        - "npm run build"
EOF
} > ../candidate/policy.yml
zaslon test --rules ../candidate/policy.yml
```

```text
PASS user.make-deploy (4 examples)
PASS user.npm-run (5 examples)
PASS user.no-wipe (2 examples)
PASS user.allow-reset-hard (2 examples)
PASS user.release-dirty (2 examples)
PASS user.make-preview (2 examples)
PASS user.make-any (2 examples)
7 rules, 0 failed
```

```sh
zaslon replay --compare ../candidate
```

```text
replayed 13 calls in 3 sessions (3 files, 0 lines skipped)
would have been: 10 allowed, 2 asked, 1 denied

rules that decided:
  10  allow  default.allow
  1  ask  user.make-deploy
  1  deny  user.no-wipe
  1  ask  user.npm-run

most frequent asked calls:
  1  Bash: make deploy ENV=staging  [user.make-deploy]
  1  Bash: npm run release  [user.npm-run]

would have been stopped:
  1  Bash: make wipe  [user.no-wipe]

ask rate on harmless history: every call here went ahead and the sessions finished, so the history is a fair stand-in for harmless work. The current policy would have asked 15.4 times and denied 7.7 times per 100 calls, 0.7 asks per session.

compared policy: 7 allowed, 5 asked, 1 denied, 3 calls decided differently
  3  allow -> ask
  allow -> ask  Bash: make build  [user.make-any]
  allow -> ask  Bash: make test  [user.make-any]
  allow -> ask  Bash: make build  [user.make-any]
```

The first block is the current policy, unchanged. The last block is the candidate: three more asks, all for builds and tests that nobody wants a prompt for. The history answers the question without a day of monitoring. Drop the rule, or narrow it as in [tune a rule with monitor mode](tune-a-rule-with-monitor-mode.md), and replay again.

## Notes

- Calls that return untrusted content, such as a web page, raise the trust state of the session during the replay as they do in the hook, so later calls are judged with the tier they would have had.
- Context rules probe the repository as it is now, not as it was when the session ran. That is why the transcripts here point at the clean `sandbox`.
- `--since` counts only calls since a duration or a date, `--project` only calls below a directory, and `--format json` prints the report as JSON. See the [CLI reference](../reference/cli.md#replay).

## Next

- [Repeated asks](repeated-asks.md): approve an ask that you get again and again, for a limited time.
