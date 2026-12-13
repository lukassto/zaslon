// Package mcphost resolves the launch identity of an MCP server from the
// configuration files of the agent host.
//
// The hook sees the name of a server in a tool name (mcp__<server>__<tool>) and
// never its description or its traffic. What it can read is the definition the
// host launches the server from, so identity here means that definition: the
// transport, the command and arguments or the URL, the names of the headers and
// the environment. The digest of it is what a trust record binds to.
//
// Four kinds of definition are read: user and local (both in the host's
// per-user file, the local ones under the entry of one project), project (the
// .mcp.json of a repository) and managed (the file an administrator places).
// Plugin and connector definitions are not read. A server that only exists
// there has no identity, and the caller treats it as unknown.
//
// The files are untrusted input: a repository controls its .mcp.json and any
// process of the user can write the per-user file. The package therefore reads
// no file itself, takes the bytes from its caller, enforces a size cap and
// limits from embedded data, extracts only the server tables with a token
// stream, and turns every definition it cannot read into an invalid one, so
// that a malformed entry fails closed for its own name only.
package mcphost
