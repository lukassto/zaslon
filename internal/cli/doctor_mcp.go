package cli

import (
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/mcp"
)

// mcpResult loads the MCP policy layers the way `zaslon mcp status` and the
// hook do. A file that cannot be read or parsed is a failure, because the
// hook then asks for every MCP call.
func (c doctorCmd) mcpResult(cfg config.Config) doctor.Result {
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return c.brokenMCP(err)
	}
	if _, err := c.loadMCP(cfg, cat); err != nil {
		return c.brokenMCP(err)
	}
	return c.result(doctor.OK, "zaslon.mcp.ok")
}

func (c doctorCmd) brokenMCP(err error) doctor.Result {
	return c.result(doctor.Fail, "zaslon.mcp.broken", "error", c.errText(err))
}
