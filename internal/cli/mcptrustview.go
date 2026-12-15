package cli

import (
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
)

// trustView is what `mcp list` and `mcp status` know about trust: the records
// and the servers the host config defines for the project. A part that cannot
// be read is left empty, because these commands only show.
type trustView struct {
	file       mcp.TrustFile
	configured []app.HostServer
	trust      *app.Trust
	project    string
	err        error
}

func (c mcpCmd) trustView(cat *mcp.Catalog) trustView {
	v := trustView{project: c.projectDir()}
	res, err := c.resolve(nil)
	if err != nil {
		v.err = err
		return v
	}
	if v.trust, err = c.trustStack(res.Config, cat, nil, false); err != nil {
		v.err = err
		return v
	}
	if v.file, err = v.trust.Store.Load(); err != nil {
		v.err = err
	}
	if servers, _, cerr := v.trust.Host.Configured(v.project); cerr == nil {
		v.configured = servers
	}
	return v
}

// servers is the union of the pinned servers, the servers with a record and
// the servers of the host config, sorted.
func (v trustView) servers(pins mcp.PinFile) []string {
	set := map[string]bool{}
	for n := range pins.Servers {
		set[n] = true
	}
	for _, r := range v.file.Records {
		set[r.Server] = true
	}
	for _, s := range v.configured {
		set[mcphost.NormalizeName(s.Entry.Name)] = true
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func (v trustView) column(server string, now time.Time) string {
	return trustColumn(v.file.ForServer(server, v.project), now)
}

// host is the definition the host config gives a server in this project.
func (v trustView) host(server string) (app.HostServer, bool) {
	for _, s := range v.configured {
		if mcphost.NormalizeName(s.Entry.Name) == server {
			return s, true
		}
	}
	return app.HostServer{}, false
}
