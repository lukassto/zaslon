package cli

import (
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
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

// trustResult checks the trust records. The trust file that does not load is a
// failure, because the hook then ignores every record and asks. A record that
// is suspended, close to its end or for a server that the host config no longer
// defines is a warning: each means the person has to look.
func (c doctorCmd) trustResult(cfg config.Config) doctor.Result {
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return c.result(doctor.Fail, "zaslon.mcp-trust.fail", "error", c.errText(err))
	}
	stack, err := c.trustStack(cfg, cat, nil, false)
	if err != nil {
		return c.result(doctor.Fail, "zaslon.mcp-trust.fail", "error", c.errText(err))
	}
	file, err := stack.Store.Load()
	if err != nil {
		return c.result(doctor.Fail, "zaslon.mcp-trust.fail", "error", c.errText(err))
	}
	project := c.projectDir()
	configured, _, herr := stack.Host.Configured(project)
	problems := c.trustProblems(file, configured, herr == nil, project, cat.Trust.WarnBefore)
	if len(problems) > 0 {
		return c.result(doctor.Warn, "zaslon.mcp-trust.warn", "problems", strings.Join(problems, " "))
	}
	return c.result(doctor.OK, "zaslon.mcp-trust.ok", "records", itoa(len(file.Records)), "untrusted", itoa(untrustedCount(file, configured, project)))
}

func (c doctorCmd) trustProblems(file mcp.TrustFile, configured []app.HostServer, hostRead bool, project string, warn time.Duration) []string {
	known := map[string]bool{}
	for _, s := range configured {
		known[mcphost.NormalizeName(s.Entry.Name)] = true
	}
	var out []string
	for _, r := range file.Records {
		for _, key := range c.trustProblem(r, hostRead && (r.Project == "" || r.Project == project) && !known[r.Server], warn) {
			out = append(out, c.Msg.Text(key, "server", r.Server, "id", r.ID, "until", r.Expires))
		}
	}
	return out
}

// trustProblem names the messages of what is wrong with a record, none when it
// needs no attention. orphaned says that the host config no longer defines the
// server of a record that applies to this project.
func (c doctorCmd) trustProblem(r mcp.TrustRecord, orphaned bool, warn time.Duration) []string {
	if r.State == mcp.StateSuspended {
		return []string{"doctor.zaslon.mcp-trust.suspended"}
	}
	if r.State != mcp.StateActive {
		return nil
	}
	var keys []string
	if now := c.Now(); !r.Expired(now) && r.Expired(now.Add(warn)) {
		keys = append(keys, "doctor.zaslon.mcp-trust.expiring")
	}
	if orphaned {
		keys = append(keys, "doctor.zaslon.mcp-trust.orphaned")
	}
	return keys
}

// untrustedCount is the number of servers of the host config that no live
// record covers.
func untrustedCount(file mcp.TrustFile, configured []app.HostServer, project string) int {
	n := 0
	for _, s := range configured {
		name := mcphost.NormalizeName(s.Entry.Name)
		covered := false
		for _, r := range file.ForServer(name, project) {
			covered = covered || r.State == mcp.StateActive
		}
		if !covered {
			n++
		}
	}
	return n
}
