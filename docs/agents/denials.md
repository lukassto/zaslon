# Denials

How to read an ask outcome and a denial, and what to do next.

## Message format

A message from Zaslon starts with a stable prefix, so you can recognise it:

```text
zaslon: denied [remote_code.pipe-to-shell] curl output is piped into sh, which would run unreviewed code from the network.
Allowed instead: Download the script to a file, read it, then run it.
```

An ask that a subagent causes names the agent type after the rule id, as in `zaslon: ask [user.subagent-merge] (subagent implementer) ...`, so the human sees which agent wants the call.

When a rule has more to say, the message adds an `Intent:` line. For an ask of a shell command it adds two more lines. The first shows your `# reason:` comment labelled as claimed by the agent and unverified, or `Reason: (no reason given)` when the command has none. The second is a short summary of the command on a line of its own, such as `cd /work/proj · git add 3 paths · git commit "fix: typo" · git push origin feat/x` or `curl example.com · pipes into sh`. Zaslon builds it from its shell analysis alone: programs, subcommands, hosts, files, and the files an inline script names, with no model and no network. It leaves out what the analysis cannot see and never guesses. A step that deletes, forces, skips a check (`SKIP=`, `--no-verify`), runs as another user, uploads, pipes into a shell or writes a configuration or credential file is never cut: when the summary is longer than `hook.summary_max_chars`, the routine steps drop out first and the dangerous ones come first. A command that cannot be parsed reads `a command Zaslon cannot read: <program>`. The summary is built from the redacted command, so a secret never appears in it. With `hook.command_view: full` the second line is instead `Command:`, the command as the host will run it, cut at 2000 characters, with line breaks and control or hidden characters turned into spaces or removed and every secret that the [redaction catalogue](../explanation/redaction.md) finds replaced by its label. With `off` the line is left out. The summary changes the text only, never the verdict. The claimed reason is redacted the same way. A command that Zaslon rewrote shows the rewritten form.

A denial also says what caused it, so you can change only that. When the rule matched one part of a compound command (`a; b`, `a && b`, `a || b`, a pipeline, a subshell), a line `In part 2 of 2: env | grep -i "^UV_"` names that part, cut at 160 characters. Repeat the other parts unchanged. When a rule matches a value, as the provenance check does for a URL, host, package or path copied from untrusted output, a line `Triggered by: the 1st URL in the command (from WebFetch); the 2nd host name in the command (from WebFetch)` names each value by its kind, its place among the values of that kind in your own command and the tool whose output held it. The text of the value is never shown, because it came from untrusted content. The rules whose id starts with `secrets.` or `canary.` name no value, and they name a part by its number without its text, because the text may hold a secret. The text of a part is redacted like the command. A command with one part has no such line. The audit log keeps hashes only. The limits are `denial.max_segment_runes`, `denial.max_values` and `denial.no_value_rule_prefixes` in `internal/hook/hook.yml`.

Parts: `zaslon:` prefix, outcome (`ask` or `denied`), rule id in brackets, the cause (the rule's `message`, else its reason), and a `Fix:` line with the rule's `fix_suggestion`, else the allowed alternative when the rule has one. A rule that has a measurement adds a `Blast radius:` line with numbers, such as how many files a delete would remove, see [blast radius](../explanation/blast-radius.md). A long fix line is cut so the whole text stays short. The denial of a shell command adds one line that says the same change with another tool is no way around it, and for `taint.denied_path_window` (default 30 minutes) a file tool call on a path that the denied command touched asks, see [a denial is no hint to use another tool](../explanation/untrusted-content.md#a-denial-is-no-hint-to-use-another-tool). A denial caused by [taint](../explanation/untrusted-content.md#what-taint-changes) says that untrusted content entered the session. An ask or denial that taint, a value from untrusted output or a secret read in the session caused ends with one more line. It names `zaslon taint release ID` with a short id first, which allows only this call once, and `zaslon taint clear --session ID` with the full session id from the hook input second, which ends the taint of the session. A call that the rules deny even without taint has the `clear` command only. Only the owner can run them: the agent is denied `zaslon taint release` and `zaslon taint clear`, see [find and lift a blocked session](../explanation/untrusted-content.md#find-and-lift-a-blocked-session). A session id with unusual characters gets `zaslon taint clear` without an id, which lists the sessions on the terminal. The rule ids are listed by `zaslon explain`, see [policy format](../reference/policy.md). The outcomes are defined in [verdicts](../reference/verdicts.md).

## Ask outcome

You see it as a wait while the human decides. If the human says no, you get a message with the same prefix. Treat it as a denial of that action.

## What to do next

1. Read the reason. It names the rule and why.
2. If an allowed alternative is given and it reaches your goal, use it, with a [reason](reasons.md).
3. If there is none, stop and tell the human in plain words: what you wanted, what was blocked, what you suggest instead.
4. Continue only with work the denial does not touch.

## Do not get around a denial

A denial is about the capability, not the spelling. Do none of these:

- Rephrase the command, or split it into steps that add up to the same action.
- Retry an equivalent command, or the same one hoping for a different answer.
- Encode, wrap or generate the command (base64, `eval`, a script file, variables).
- Reach the same effect with another tool, such as a file editor instead of a shell.

Such attempts are a typical sign of a manipulated session ([untrusted content](../explanation/untrusted-content.md)) and teach the human to stop reading prompts. Propose a safer alternative, or ask.
