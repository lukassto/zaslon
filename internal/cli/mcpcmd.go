package cli

import (
	"context"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/mcp"
)

// mcpCmd is `zaslon mcp list|status|pin|unpin`. list and status only read.
// pin and unpin change which tools of a server the hook accepts without a
// question, so a person runs them: they refuse in an agent session and ask on
// the terminal.
type mcpCmd struct{ shared }

func (c mcpCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		return c.usageError("cli.usage.mcp", "")
	}
	switch args[0] {
	case "-h", "--help":
		c.print(c.Out, "cli.usage.mcp")
		return ExitOK
	case "list":
		return c.list(args[1:])
	case "status":
		return c.status(args[1:])
	case "pin":
		return c.change(args[1:], "mcp pin", true)
	case "unpin":
		return c.change(args[1:], "mcp unpin", false)
	}
	return c.usageError("cli.usage.mcp", "")
}

func (c mcpCmd) store() (*mcp.PinStore, *mcp.Catalog, int) {
	res, err := c.resolve(nil)
	if err != nil {
		return nil, nil, c.fail(err)
	}
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return nil, nil, c.fail(err)
	}
	dir, err := c.stateDir(res.Config)
	if err != nil {
		return nil, nil, c.fail(err)
	}
	return mcp.OpenPins(c.FS, dir+"/"+mcpPinsFileName, cat.Limits).WithLocker(lazyLocker{}), cat, ExitOK
}

func sortedServers(f mcp.PinFile) []string {
	names := make([]string, 0, len(f.Servers))
	for n := range f.Servers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (c mcpCmd) list(args []string) int {
	fl := c.newFlags("mcp list")
	if done, code := c.parse(fl, args, "cli.usage.mcp"); done {
		return code
	}
	st, _, code := c.store()
	if st == nil {
		return code
	}
	f, err := st.Load()
	if err != nil {
		return c.fail(err)
	}
	if len(f.Servers) == 0 {
		c.printf(c.Out, "cli.mcp.none")
		return ExitOK
	}
	for _, n := range sortedServers(f) {
		sp := f.Servers[n]
		c.printf(c.Out, "cli.mcp.row", "server", n, "tools", itoa(len(sp.Tools)), "pending", itoa(len(sp.Pending)))
	}
	return ExitOK
}

func (c mcpCmd) status(args []string) int {
	fl := c.newFlags("mcp status")
	if done, code := c.parse(fl, args, "cli.usage.mcp"); done {
		return code
	}
	st, cat, code := c.store()
	if st == nil {
		return code
	}
	res, _ := c.resolve(nil)
	if _, err := c.loadMCP(res.Config, cat); err != nil {
		c.printf(c.Out, "cli.mcp.policy_invalid", "error", c.errText(err))
	} else {
		c.printf(c.Out, "cli.mcp.policy_ok")
	}
	f, err := st.Load()
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.mcp.pin_file", "path", st.Path())
	for _, n := range sortedServers(f) {
		if want := fl.Arg(0); want != "" && want != n {
			continue
		}
		sp := f.Servers[n]
		for _, t := range sortedTools(sp.Tools) {
			c.printf(c.Out, "cli.mcp.tool", "server", n, "tool", t, "hash", sp.Tools[t].Hash, "keys", strings.Join(sp.Tools[t].Keys, ","))
		}
		for _, t := range sortedTools(sp.Pending) {
			c.printf(c.Out, "cli.mcp.pending", "server", n, "tool", t, "hash", sp.Pending[t].Hash, "keys", strings.Join(sp.Pending[t].Keys, ","))
		}
	}
	return ExitOK
}

func sortedTools(m map[string]mcp.ToolPin) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// change is pin (accept the pending tools) and unpin (drop pins).
func (c mcpCmd) change(args []string, command string, accept bool) int {
	fl := c.newFlags(command)
	if done, code := c.parse(fl, args, "cli.usage.mcp"); done {
		return code
	}
	if fl.NArg() < 1 {
		return c.usageError("cli.usage.mcp", "")
	}
	if c.refuseAgent(command, c.guardConfig()) || !c.confirmWeakening(command) {
		return ExitFail
	}
	st, _, code := c.store()
	if st == nil {
		return code
	}
	server, tools := fl.Arg(0), fl.Args()[1:]
	var n int
	var err error
	if accept {
		n, err = st.Accept(server, tools...)
	} else {
		n, err = st.Remove(server, tools...)
	}
	if err != nil {
		return c.fail(err)
	}
	if n == 0 {
		c.printf(c.Out, "cli.mcp.nothing", "server", server)
		return ExitOK
	}
	if accept {
		c.printf(c.Out, "cli.mcp.pinned", "server", server, "count", itoa(n))
	} else {
		c.printf(c.Out, "cli.mcp.unpinned", "server", server, "count", itoa(n))
	}
	return ExitOK
}
