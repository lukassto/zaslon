package app

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
)

// ProjectConfigName is the file of a repository that defines MCP servers.
const ProjectConfigName = ".mcp.json"

// TrustHost finds the launch identity of an MCP server in the config files of
// the host: the per-user file, the .mcp.json of the project and the managed
// file. It is the one place that knows which files those are.
type TrustHost struct {
	Resolver *HostResolver
	// UserFile is the per-user file of the host, ManagedFile the file an
	// administrator places, empty when the platform has none.
	UserFile    string
	ManagedFile string
	// UserFileErr says why UserFile is unknown. Every lookup fails with it,
	// because a definition in the file that the host really reads could shadow
	// one that is trusted.
	UserFileErr error
}

// ErrRelativeConfigDir means CLAUDE_CONFIG_DIR is not an absolute path.
var ErrRelativeConfigDir = errors.New("app: CLAUDE_CONFIG_DIR is not an absolute path")

// HostServer is a server found in a host config file: its entry and the file.
type HostServer struct {
	Entry  mcphost.Entry
	Source string
}

// collected is everything the files of one project define.
type collected struct {
	servers []HostServer
	managed bool
}

// collect reads the files for a project. Any file that cannot be read gives
// an error, because a missing definition could be the one that shadows a
// trusted one.
func (h *TrustHost) collect(project string) (collected, error) {
	var out collected
	if h.UserFileErr != nil {
		return collected{}, h.UserFileErr
	}
	files := []HostFile{{Path: h.UserFile, Kind: mcphost.FileUser}}
	if project != "" {
		files = append(files, HostFile{Path: filepath.Join(project, ProjectConfigName), Kind: mcphost.FileProject})
	}
	if h.ManagedFile != "" {
		files = append(files, HostFile{Path: h.ManagedFile, Kind: mcphost.FileManaged})
	}
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		ids, err := h.Resolver.Lookup(f, project)
		if err != nil {
			return collected{}, err
		}
		if f.Kind == mcphost.FileManaged && ids.Present {
			out.managed = true
		}
		for _, e := range ids.Entries {
			out.servers = append(out.servers, HostServer{Entry: e, Source: f.Path})
		}
	}
	return out, nil
}

func (c collected) entries() []mcphost.Entry {
	es := make([]mcphost.Entry, len(c.servers))
	for i, s := range c.servers {
		es[i] = s.Entry
	}
	return es
}

func (c collected) resolve(server string) (HostServer, error) {
	e, err := mcphost.ResolveEntry(c.entries(), c.managed, server)
	if err != nil {
		return HostServer{}, err
	}
	for _, s := range c.servers {
		if s.Entry.Scope == e.Scope && s.Entry.Name == e.Name {
			return s, nil
		}
	}
	return HostServer{}, mcphost.ErrNotFound
}

// Server returns the definition the host starts for a server name in a project.
func (h *TrustHost) Server(server, project string) (HostServer, error) {
	c, err := h.collect(project)
	if err != nil {
		return HostServer{}, err
	}
	return c.resolve(server)
}

// Identity is [TrustHost.Server] in the form a trust record compares with.
func (h *TrustHost) Identity(server, project string) (*mcp.Identity, error) {
	s, err := h.Server(server, project)
	if err != nil {
		return nil, err
	}
	return s.Identity(), nil
}

// Identity converts a found server to what a trust record is bound to.
func (s HostServer) Identity() *mcp.Identity {
	return &mcp.Identity{Scope: string(s.Entry.Scope), Source: s.Source, Digest: s.Entry.Digest, Summary: LaunchLine(s.Entry.Summary)}
}

// Configured lists every server the host would start for a project, by name.
// A name that is ambiguous or whose definition is invalid is left out of the
// list and counted, because it has no identity to trust.
func (h *TrustHost) Configured(project string) (servers []HostServer, skipped int, err error) {
	c, err := h.collect(project)
	if err != nil {
		return nil, 0, err
	}
	seen := map[string]bool{}
	for _, s := range c.servers {
		name := mcphost.NormalizeName(s.Entry.Name)
		if seen[name] {
			continue
		}
		seen[name] = true
		got, rerr := c.resolve(name)
		if rerr != nil {
			skipped++
			continue
		}
		servers = append(servers, got)
	}
	sort.Slice(servers, func(i, j int) bool { return servers[i].Entry.Name < servers[j].Entry.Name })
	return servers, skipped, nil
}

// LaunchLine renders what a person is shown before trusting a server: the
// command and arguments or the URL, and the names (never the values) of the
// environment variables and headers. The exact line matters, because it is
// what the host will start.
func LaunchLine(s mcphost.Summary) string {
	var parts []string
	if s.Type != "" && s.Type != "stdio" {
		parts = append(parts, s.Type)
	}
	if s.Command != "" {
		parts = append(parts, s.Command)
	}
	parts = append(parts, s.Args...)
	if s.URL != "" {
		parts = append(parts, s.URL)
	}
	if s.HeadersHelper != "" {
		parts = append(parts, "[headers helper: "+s.HeadersHelper+"]")
	}
	if len(s.HeaderNames) > 0 {
		parts = append(parts, "[headers: "+strings.Join(s.HeaderNames, ",")+"]")
	}
	if len(s.EnvNames) > 0 {
		parts = append(parts, "[env: "+strings.Join(s.EnvNames, ",")+"]")
	}
	return strings.Join(parts, " ")
}
