# Use the analyst MCP server

The analyst server lets an MCP client ask questions about the audit log and the rules of Zaslon: query the audit views, explain what a command would get, and check a draft rule. It is read-only and opens no port. What each tool takes and returns is in [the analyst server](../reference/mcp.md#the-analyst-server).

## Turn it on

It is off. Switch it on once, on a terminal of your own:

```sh
zaslon config set mcp.analyst.enabled true
```

The command asks for your confirmation, like every command that changes the configuration. The server also needs `zaslon-ui` of the same version next to `zaslon`, see [use the dashboard](use-the-dashboard.md#start-it).

## Register it with a client

The server speaks MCP over standard input and output. Register the command `zaslon` with the arguments `mcp analyst` in the settings of your client. Most clients take a block like this:

```json
{
  "mcpServers": {
    "zaslon-analyst": { "command": "zaslon", "args": ["mcp", "analyst"] }
  }
}
```

## Which clients fit

Use a client that does not run inside a guarded agent session, for example a desktop chat client or an editor that you operate yourself. The server refuses inside an agent session, with the same environment markers as `zaslon ui`, and the policy denies a guarded agent to start it or to register it. This keeps the agent that Zaslon watches from reading its own audit log through a side door.

A client that speaks MCP protocol 2025-06-18, 2025-03-26 or 2024-11-05 works. Batches are not supported.

## Ask it things

- "Which rules asked most often last week?" runs a `SELECT` over the audit views.
- "What would `git push --force origin main` get?" runs `explain` under the current rules.
- "Write a rule that asks before `terraform destroy`." returns a draft that is checked and tried against sample commands, with nothing written to a policy file.

A person applies a draft, in the dashboard or by editing the policy file, see [rule drafts](../reference/dashboard-api.md#rule-drafts).
