package cli

import (
	"context"
)

// analystFlag is the flag that makes zaslon-ui serve the analyst MCP server on
// its standard input and output instead of the dashboard.
const analystFlag = "--mcp-analyst"

// analyst is `zaslon mcp analyst`. The server needs the audit index, which only
// the zaslon-ui binary carries, so this command checks the rules of the start
// and hands the terminal to it, like `zaslon ui`. It starts nothing in an agent
// session and nothing while mcp.analyst.enabled is off.
func (c mcpCmd) analyst(ctx context.Context, args []string) int {
	if len(args) > 0 {
		return c.usageError("cli.usage.mcp", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	if c.refuseAgent("mcp analyst", res.Config) {
		return ExitFail
	}
	if !res.Config.MCP.Analyst.Enabled {
		c.print(c.Err, "cli.mcp.analyst_off")
		return ExitFail
	}
	ui := uiCmd(c)
	if !ui.hasHost() {
		return ExitFail
	}
	bin := ui.uiPath()
	if !ui.ready(ctx, bin) {
		return ExitFail
	}
	places, ok := ui.places(res.Config)
	if !ok {
		return ExitFail
	}
	return c.UI.Foreground(ctx, bin, append(places, analystFlag))
}
