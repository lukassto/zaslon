# Stop the same ask from repeating

Zaslon asks about a call that is risky in some projects and harmless in yours. This page shows three ways to stop the repeats, from the narrowest to the widest.

## One kind of command

When you let the same ask run again and again, `zaslon learn` finds it in the audit log:

```sh
zaslon learn --suggest
zaslon learn --apply ID
```

The approval covers one rule, one command shape and one project, for two weeks. See [approvals](../reference/approvals.md#learned-approvals).

## One command, once

To approve a command that asks right now, for an hour:

```sh
zaslon allow --command "git push --force origin my-branch"
```

## A directory or a session for a few hours

Sometimes you work in a scratch directory and want no asks at all for an afternoon. Release the directory in your own terminal, outside the agent:

```sh
zaslon allow --dir ~/workspace/scratch --for 4h
```

The command shows what it covers and asks for a yes. Inside the directory, every ask is lowered to an allow until the time is up. A call counts as inside only when its working directory and every path it touches are inside, so a command that also reads `/etc` or follows a link out of the directory still asks.

To release one session instead, pass its id. Add `--subagents` when the subagents of that session should be covered too:

```sh
zaslon allow --session SESSION_ID --for 2h --subagents
```

Check what you have and remove it early when you are done:

```sh
zaslon allow list
zaslon allow revoke ID
```

To see whether a release would lower a given ask, run `zaslon explain` with the same directory:

```sh
zaslon explain --cwd ~/workspace/scratch "git push --force origin main"
```

A release lasts at most 24 hours and cannot be extended. It never lowers a deny, a rule of the guard itself, a private key, cloud credential or secret rule, or a call of a session that saw untrusted content. An agent cannot create one. The details are in [approvals](../reference/approvals.md#releasing-a-directory-or-a-session).
