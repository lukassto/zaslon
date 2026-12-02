# The zaslon-learn skill

`skills/zaslon-learn/SKILL.md` is a Claude Code skill that lets an agent show you what Zaslon learned: which asks repeat, and whether a rule is worth reporting upstream. Install it with `zaslon init --skill`. It goes to `~/.claude/skills/zaslon-learn` for the user scope and to `.claude/skills/zaslon-learn` for the project and local scopes, and `init` asks before it writes.

## What the skill allows

The agent may run two read-only commands:

- `zaslon learn --suggest`
- `zaslon improve --dry-run`

It shows the output to you and says what a suggestion would allow. You decide, in your own terminal, with `zaslon learn --apply ID` or `zaslon improve --open`. Both ask on `/dev/tty`, and an agent session is refused. The skill tells the agent never to run `zaslon allow`, `--apply` or `--open`, and never to provoke an ask to make a suggestion appear. See [approvals](../reference/approvals.md) and the [threat model](../explanation/threat-model.md#approvals-and-learning-can-be-provoked).
