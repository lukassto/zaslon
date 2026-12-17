// Package mcpanalyst is a stdio MCP server that gives an analyst agent
// read-only access to the audit data and the rule engine: the tools query,
// explain and draft_rule.
//
// It adds no engine of its own. The data comes from the audit index views and
// limits of the dashboard Query page, the verdicts from the guard binary, the
// same as `zaslon explain --json` and the dashboard's rule drafting. A draft is
// judged in a private temporary directory and never saved. The server speaks
// newline-delimited JSON-RPC over standard input and output and has no network
// code. It runs inside zaslon-ui, which `zaslon mcp analyst` starts when
// mcp.analyst.enabled is on and the process is not an agent session.
package mcpanalyst
