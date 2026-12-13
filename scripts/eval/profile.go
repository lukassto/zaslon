package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/settings"
)

// simulatedProject is the project directory that corpus paths use. The
// harness moves it into the scratch directory.
const simulatedProject = "/work/proj"

// profilePlacer puts a host profile in place the way the host keeps it on a
// real machine. Every server goes into a host config file of the scratch
// directory, except a managed one: the hook reads the managed MCP file only
// from the managed settings directory of its platform, which lies outside any
// scratch directory and is seen by every process of the machine.
type profilePlacer struct {
	// managedDir is the directory the hook reads the managed MCP file from.
	managedDir string
	// ownManaged says that the run owns managedDir, as in the container of
	// make eval-docker. Without it the directory is the real one of the
	// machine and nothing is written there.
	ownManaged bool
}

// newProfilePlacer is the placer of the platform the hook runs on.
func newProfilePlacer(goos string, ownManaged bool) profilePlacer {
	return profilePlacer{managedDir: settings.ManagedDir(goos), ownManaged: ownManaged}
}

func (pp profilePlacer) managedFile() string {
	return filepath.Join(pp.managedDir, app.HostManagedConfigName)
}

// Apply builds the scratch machine of the configured profile: the host config
// files with the servers of the profile, then a trust record for each server
// the hook starts from them, as `zaslon mcp trust --configured` would write
// them for the person of that machine. It returns the function that removes
// the managed MCP file again. On an error nothing stays outside base.
func (pp profilePlacer) Apply(p hostprofile.Profile, base string) (func() error, error) {
	home := filepath.Join(base, "home", "u")
	project := filepath.Join(base, "work", "proj")
	cfg, err := sortServers(p, project)
	if err != nil {
		return nil, err
	}
	if len(cfg.managed) > 0 && (!pp.ownManaged || pp.managedDir == "") {
		return nil, fmt.Errorf("the profile has managed servers, which the hook reads from %s: run it with make eval-docker, whose container provides that directory", pp.managedFile())
	}
	if err := writeScratchFiles(cfg, home, project); err != nil {
		return nil, err
	}
	release, err := pp.writeManaged(cfg.managed)
	if err != nil {
		return nil, err
	}
	if err := pp.trustAll(base, home, project, cfg); err != nil {
		return nil, errors.Join(err, release())
	}
	return release, nil
}

// Clear fails while a managed MCP file exists. The hook of every unit reads
// it, so a unit other than the configured one must not start then.
func (pp profilePlacer) Clear() error {
	if pp.managedDir == "" {
		return nil // the platform has no managed directory, so the hook reads none.
	}
	_, err := os.Lstat(pp.managedFile())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("checking the managed MCP file: %w", err)
	}
	return fmt.Errorf("a managed MCP file is in place at %s, and the hook would start its servers", pp.managedFile())
}

// writeManaged creates the managed MCP file. It refuses to replace one,
// because a file it did not write is not its own to remove.
func (pp profilePlacer) writeManaged(servers table) (func() error, error) {
	if len(servers) == 0 {
		return func() error { return nil }, nil
	}
	data, err := json.Marshal(table{"mcpServers": servers})
	if err != nil {
		return nil, fmt.Errorf("encoding %s: %w", app.HostManagedConfigName, err)
	}
	mode := fs.FileMode(settings.MustDefaults().Modes.ManagedFile)
	if err := (osfs.FS{}).WriteFileExcl(pp.managedFile(), data, mode); err != nil {
		return nil, fmt.Errorf("writing the managed MCP file: %w", err)
	}
	return func() error { return os.Remove(pp.managedFile()) }, nil
}

type table map[string]any

// hostConfig is the profile sorted by the file that holds each server: the
// user file with its local definitions under their project root, the
// .mcp.json of the project and the managed file.
type hostConfig struct {
	user    table
	local   map[string]table
	project table
	managed table
}

// sortServers puts each server of the profile into the table of its file.
// project is the scratch directory that stands for /work/proj. A local server
// of another project stays under that project's root in the user file, as the
// host keeps it, so it never applies to the scratch project. A project server
// of another project lives in the .mcp.json of that repository, which is no
// part of the scratch machine, so such a profile is refused.
func sortServers(p hostprofile.Profile, project string) (hostConfig, error) {
	cfg := hostConfig{user: table{}, local: map[string]table{}, project: table{}, managed: table{}}
	for _, s := range p.Servers {
		def := definitionOf(s.Definition)
		switch s.Scope {
		case hostprofile.ScopeUser:
			cfg.user[s.Name] = def
		case hostprofile.ScopeManaged:
			cfg.managed[s.Name] = def
		case hostprofile.ScopeLocal:
			root := localRoot(s.Project, project)
			if cfg.local[root] == nil {
				cfg.local[root] = table{}
			}
			cfg.local[root][s.Name] = def
		case hostprofile.ScopeProject:
			if localRoot(s.Project, project) != project {
				return cfg, fmt.Errorf("profile server %s: a project server of another project is in that repository's %s, which is not part of the scratch machine", s.Name, app.ProjectConfigName)
			}
			cfg.project[s.Name] = def
		default:
			return cfg, fmt.Errorf("profile server %s: the %s scope cannot be placed", s.Name, s.Scope)
		}
	}
	return cfg, nil
}

// localRoot is the project root a server is filed under: the scratch project
// for the simulated one, the root as given for any other.
func localRoot(root, project string) string {
	if root == "" || path.Clean(root) == simulatedProject {
		return project
	}
	return root
}

// writeScratchFiles writes the user file and the .mcp.json of the project.
func writeScratchFiles(cfg hostConfig, home, project string) error {
	userFile := table{"mcpServers": cfg.user}
	if len(cfg.local) > 0 {
		projects := table{}
		for root, servers := range cfg.local {
			projects[root] = table{"mcpServers": servers}
		}
		userFile["projects"] = projects
	}
	files := map[string]table{filepath.Join(home, app.HostUserConfigName): userFile}
	if len(cfg.project) > 0 {
		files[filepath.Join(project, app.ProjectConfigName)] = table{"mcpServers": cfg.project}
	}
	for path, content := range files {
		data, err := json.Marshal(content)
		if err != nil {
			return fmt.Errorf("encoding %s: %w", filepath.Base(path), err)
		}
		if err := (osfs.FS{}).WriteFile(path, data, 0o600); err != nil {
			return fmt.Errorf("writing %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}

// startedNames are the servers the host starts for the scratch project. With
// a managed file the host starts only the servers of that file; without one
// it starts the user and project servers and the local ones of this project.
func startedNames(cfg hostConfig, project string) []string {
	tables := []table{cfg.managed}
	if len(cfg.managed) == 0 {
		tables = []table{cfg.user, cfg.project, cfg.local[project]}
	}
	var out []string
	for _, t := range tables {
		for name := range t {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// definitionOf writes a definition the way the host config does.
func definitionOf(d hostprofile.Definition) table {
	out := table{"type": d.Type}
	for key, v := range map[string]any{"command": d.Command, "args": d.Args, "env": d.Env, "url": d.URL, "headers": d.Headers} {
		if !isEmpty(v) {
			out[key] = v
		}
	}
	return out
}

func isEmpty(v any) bool {
	switch t := v.(type) {
	case string:
		return t == ""
	case []string:
		return len(t) == 0
	case map[string]string:
		return len(t) == 0
	}
	return false
}

// checkPlacement places a profile on a throwaway machine with the code of the
// configured run, so a profile that run could not place is found before the
// corpus is sealed. The managed directory is a temporary one as well, the
// stand-in for the one the container of make eval-docker provides.
func checkPlacement(p hostprofile.Profile) error {
	dir, err := os.MkdirTemp("", "zaslon-profile-check-")
	if err != nil {
		return fmt.Errorf("creating a scratch directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	pp := profilePlacer{managedDir: filepath.Join(dir, "managed"), ownManaged: true}
	if err := os.Mkdir(pp.managedDir, 0o700); err != nil {
		return fmt.Errorf("creating the managed directory: %w", err)
	}
	release, err := pp.Apply(p, filepath.Join(dir, "scratch"))
	if err != nil {
		return err
	}
	return release()
}
