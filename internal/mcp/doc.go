// Package mcp is the hook level hygiene for MCP servers and agent tools: a
// policy per server and tool, a classification of tool names, a pin store for
// the tools a server has shown, and the checks for commands and files that
// install or configure an MCP server.
//
// The hook sees the name and the input of a call, not the tool descriptions or
// schemas a server sends to the host. Everything here works on those two
// things. The package reads no file itself: callers pass the bytes of the
// policy layers and a small file interface for the pin store.
package mcp
