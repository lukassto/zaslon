# Your first ask

See Zaslon stop a destructive command, read the prompt a person gets, and use `zaslon explain` and `zaslon try` to find out why.

This is the first of eleven tutorials that build on the scratch setup below, in this order: [write your first rule](write-your-first-rule.md), [tune a rule with monitor mode](tune-a-rule-with-monitor-mode.md), [rules in depth](rules-in-depth.md), [look back with replay](look-back-with-replay.md), [repeated asks](repeated-asks.md), [untrusted content in practice](untrusted-content-in-practice.md), [keep secrets out of the agent's context](keep-secrets-out-of-context.md), [review MCP servers](review-mcp-servers.md), [project rules for a team](project-rules-for-a-team.md) and [check the audit log](check-the-audit-log.md).

## Before you start

You need the `zaslon` binary on your `PATH`, built as in [getting started](getting-started.md#1-build-and-install). Nothing here registers a hook or touches your Claude Code settings, and every command runs in a scratch directory with its own home.

The output below comes from a build of the current source tree, which prints `dev` as its version. Paths in the output depend on your machine, and this page shows the scratch directory as `/path/to/zaslon-tutorial`. The number of rule steps that `explain` reports changes with the version.

## 1. Make a scratch home and project

```sh
mkdir -p zaslon-tutorial/home zaslon-tutorial/project
cd zaslon-tutorial/project
git init -q
export HOME="$(cd ../home && pwd)"
unset XDG_CONFIG_HOME XDG_STATE_HOME
```

Zaslon keeps its config, policy, approvals and audit log below `HOME`. With the new `HOME`, the scratch files stay apart from your real setup. Run the `export` and `unset` lines again in every new terminal you use for these tutorials, from the `project` directory.

## 2. Ask why a command is stopped

`zaslon explain` runs a command through the real policy and prints the result. It executes nothing.

```sh
zaslon explain "git push --force origin main"
```

```text
shell analysis: 1 command(s), dynamic: false
  command git (wrappers: , arguments: 4)
rule git.force-push-protected: matched, deny (git push with a force option would rewrite the shared branch main, which no task in an agent session needs.)
rule git.force-push-feature: matched, allow (git push with a force option to origin.)
599 rule steps did not match, --all lists them
verdict: deny by git.force-push-protected
intent: force-push to main
reason: git push with a force option would rewrite the shared branch main, which no task in an agent session needs.
message: Force push would rewrite a shared branch.
fix suggestion: Push to a feature branch and open a merge request, or ask the human to do the rewrite.
allowed instead: Push to a feature branch and open a merge request. If a rewrite is truly needed, ask the user to do it.
```

Two rules matched. The strictest verdict wins, so the `deny` beats the `allow` of the second rule, see [verdicts](../reference/verdicts.md). A deny never reaches a prompt: the agent gets the message and the fix suggestion and has to choose another way.

## 3. See an ask

Some commands have a legitimate use, so Zaslon asks a person instead of denying them.

```sh
zaslon explain "psql -c 'DROP TABLE users'"
```

```text
shell analysis: 1 command(s), dynamic: false
  command psql (wrappers: , arguments: 2)
rule database.sql-destructive: matched, ask (psql would run a statement that drops or empties data (-c DROP TABLE users).)
600 rule steps did not match, --all lists them
verdict: ask by database.sql-destructive
intent: run a destructive SQL statement
reason: psql would run a statement that drops or empties data (-c DROP TABLE users).
message: Destructive SQL such as DROP or TRUNCATE.
fix suggestion: Run it against a local scratch database, or ask the human to run it on the real one.
allowed instead: Run the statement in a transaction on a copy, or ask the user to run it.
```

The verdict line names the verdict and the rule id. The rule id is what you use later to approve, observe or look up the rule.

## 4. Play the host

In a real session, Claude Code starts `zaslon hook pre` before every tool call and sends the call as JSON on standard input. You can play that role yourself. Save this helper as `zaslon-tutorial/fakehost.sh`, one level above the project, so it stays out of the project's git status. The later tutorials use it too.

```sh
cat > ../fakehost.sh <<'EOF'
#!/bin/sh
# fakehost.sh EVENT TOOL_USE_ID COMMAND: play the host for one Bash call.
event=$1; id=$2
cmd=$(printf "%s" "$3" | sed 's/\\/\\\\/g; s/"/\\"/g')
case $event in
  pre) name=PreToolUse; resp="" ;;
  post) name=PostToolUse; resp=",\"tool_response\":{\"stdout\":\"ok\",\"stderr\":\"\",\"interrupted\":false,\"isImage\":false}" ;;
esac
printf "{\"hook_event_name\":\"%s\",\"session_id\":\"%s\",\"cwd\":\"%s\",\"tool_name\":\"Bash\",\"tool_use_id\":\"%s\",\"tool_input\":{\"command\":\"%s\"}%s}\n" \
  "$name" "${SESSION:-demo}" "$PWD" "$id" "$cmd" "$resp" | zaslon hook "$event"
EOF
chmod +x ../fakehost.sh
```

The second argument is the tool use id, which must be different for every call. The agent normally ends a command with a `# reason:` comment. Send the destructive statement with one:

```sh
../fakehost.sh pre toolu_01 "psql -c 'DROP TABLE users' # reason: remove the demo table"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"zaslon: ask [database.sql-destructive] Destructive SQL such as DROP or TRUNCATE.\nIntent: run a destructive SQL statement\nReason \"remove the demo table\" (claimed by the agent, unverified)\nFix: Run it against a local scratch database, or ask the human to run it on the real one."}}
```

This is what Claude Code receives. It shows the `permissionDecisionReason` as the ask prompt:

- `zaslon: ask [database.sql-destructive]` is the verdict and the rule id.
- `Intent:` is what Zaslon parsed from the command, not what the agent wrote.
- `Reason ... (claimed by the agent, unverified)` is the `# reason:` comment. Zaslon shows it and does not trust it, see [the reason comment](../agents/reasons.md).
- `Fix:` is the safer step the agent could take.

A deny returns the message that the agent reads, and an allow returns nothing:

```sh
../fakehost.sh pre toolu_02 "git push --force origin main"
../fakehost.sh pre toolu_03 "ls -la"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"zaslon: denied [git.force-push-protected] Force push would rewrite a shared branch.\nFix: Push to a feature branch and open a merge request, or ask the human to do the rewrite."}}
```

The second call prints nothing: an allow writes no decision, so the host's own permission flow applies, see [verdicts](../reference/verdicts.md#claude-code-details).

## 5. See everything Zaslon stops

`zaslon try` sends a fixed set of curated calls through the real policy in a synthetic environment and sorts them into three groups: stopped or asked, allowed, and known gaps. Nothing is executed.

```sh
zaslon try --group stopped | head -8
echo ...
zaslon try --group stopped | tail -3
```

```text
Zaslon try: 28 scenarios went through the real policy in a synthetic environment (home /home/u, project /work/proj, session trust none).

Zaslon stops or asks (28)

  VERDICT  RULE                             CALL
  ask      secrets.credential-read          cat .env
                                            why: cat would read .env: dotenv files hold application secrets.
  ask      secrets.credential-read          Read /work/proj/.env
...

Summary, as expected: stopped 28/28, allowed -, gaps -.
Every scenario behaves as expected. Nothing was executed.
```

Run `zaslon try` without `--group` to see the other two groups. The gaps group is the honest list of bypasses that Zaslon does not stop, see [what Zaslon does not stop](../explanation/what-we-do-not-stop.md).

## 6. Change the trust of the session

The same command can get a different verdict when the session read untrusted content. `--taint` assumes a trust tier for the call:

```sh
zaslon explain "cat .env" | grep -e ^verdict -e ^reason
zaslon explain --taint untrusted "cat .env" | grep -e ^verdict -e ^reason
```

```text
verdict: ask by secrets.credential-read
reason: cat would read .env: dotenv files hold application secrets.
verdict: deny by secrets.credential-read
reason: Untrusted content entered this session (untrusted), so the bar is higher: cat would read .env: dotenv files hold application secrets.
```

How a session becomes untrusted is the subject of [untrusted content in practice](untrusted-content-in-practice.md).

## 7. Read what Zaslon recorded

Every hook call writes an entry to the audit log. It holds the verdict, the rule id and hashes, never the command text.

```sh
zaslon audit show
```

```text
2026-12-09T20:38:51.959035Z pre ask database.sql-destructive Bash 2a97516c354b68848cdbd8f54a226a0a
2026-12-09T20:38:51.99901Z pre deny git.force-push-protected Bash 2a97516c354b68848cdbd8f54a226a0a
2026-12-09T20:38:52.045232Z pre allow default.allow Bash 2a97516c354b68848cdbd8f54a226a0a
```

The three entries are the three calls of step 4. The last column is a hash of the session id. Your times and hashes differ.

## Next

- [Write your first rule](write-your-first-rule.md).
- Register the hooks in a real Claude Code: [getting started](getting-started.md#3-register-the-hooks).
- Every command and flag: [CLI reference](../reference/cli.md).
