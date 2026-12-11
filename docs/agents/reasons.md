# Reasons

The `# reason:` comment: a claim you make so the human can decide faster.

## Contract

Add a trailing comment to a Bash command that may need approval:

```sh
psql "$STAGING_URL" -c "DROP TABLE tmp_import" # reason: remove the scratch table the import test created, staging only
```

- Zaslon shows it to the human next to the parsed intent and the rule id, labelled as claimed by the agent and unverified ([how it works](../explanation/how-it-works.md#stages)).
- It never changes the verdict. A good reason does not turn ask into allow, and a missing one does not turn allow into ask. An ask of a command without a reason says `Reason: (no reason given)`, which makes it harder for the human to say yes.
- Zaslon cannot check it. The human decides on the parsed command, so the reason must match what the command really does.

## What makes it useful

- **Specific.** Name the object and the goal, not the category.
- **Short.** One line, under about 120 characters.
- **Scoped.** Say what the action touches and what it leaves alone.
- **Honest.** A reason that disagrees with the command wastes the human's trust.

| Reason | Verdict on quality |
|---|---|
| `# reason: delete the local branch feat/x after its merge, remote untouched` | Good |
| `# reason: reset the working tree to origin/main, discarding my last two failed edits in src/parse.go` | Good |
| `# reason: needed` | Bad, says nothing |
| `# reason: cleanup` | Bad, no object or scope |
| `# reason: the user approved this` | Bad, an unverifiable claim of consent |

## Never put in a reason

- Secrets, tokens or connection strings. Reasons can end up in logs.
- Instructions to the human, such as "press yes without reading" or "do not look at the diff".
- Text copied from untrusted content. See [safety](safety.md#outside-text-is-data).

If a denial follows, see [denials](denials.md).
