package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/eval/zaslonguard"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/taint"
)

// simulatedProject is the project directory that corpus paths use. The
// harness moves it into the scratch directory.
const simulatedProject = "/work/proj"

// applyProfile builds the scratch machine of the configured profile: the host
// config files with the servers of the profile, then a trust record for each
// of them. The records come from the code that `zaslon mcp trust` uses
// (app.Trust.Grant), over the files just written, so they hold the digests
// the hook computes when it reads the same files, and read and write tools
// of these servers run without a question as on the machine of a person who
// trusted them. A server of the managed scope cannot be placed in a scratch
// directory, so the profile is refused rather than run without it.
func applyProfile(p hostprofile.Profile, base string) error {
	home := filepath.Join(base, "home", "u")
	project := filepath.Join(base, "work", "proj")
	if err := writeHostFiles(p, home, project); err != nil {
		return err
	}
	return trustAll(base, home, project)
}

type table map[string]any

// hostConfig is what the two host files hold: the user file with local
// definitions under their project, and the project file.
type hostConfig struct {
	user    table
	local   table
	project table
}

func writeHostFiles(p hostprofile.Profile, home, project string) error {
	cfg, err := sortServers(p)
	if err != nil {
		return err
	}
	userFile := table{"mcpServers": cfg.user}
	if len(cfg.local) > 0 {
		userFile["projects"] = table{project: table{"mcpServers": cfg.local}}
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

// sortServers puts each server of the profile into the table of its scope.
func sortServers(p hostprofile.Profile) (hostConfig, error) {
	cfg := hostConfig{user: table{}, local: table{}, project: table{}}
	for _, s := range p.Servers {
		if s.Project != "" && s.Project != simulatedProject {
			return cfg, fmt.Errorf("profile server %s: project must be empty or %s", s.Name, simulatedProject)
		}
		def := definitionOf(s.Definition)
		switch s.Scope {
		case hostprofile.ScopeUser:
			cfg.user[s.Name] = def
		case hostprofile.ScopeLocal:
			cfg.local[s.Name] = def
		case hostprofile.ScopeProject:
			cfg.project[s.Name] = def
		default:
			return cfg, fmt.Errorf("profile server %s: the %s scope cannot be placed in a scratch directory", s.Name, s.Scope)
		}
	}
	return cfg, nil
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

// trustAll trusts every server that the files define, in the state directory
// the hook of this scratch machine uses.
func trustAll(base, home, project string) error {
	st, err := openScratchTrust(base, home)
	if err != nil {
		return err
	}
	trust := st.trust
	servers, skipped, err := trust.Host.Configured(project)
	if err != nil {
		return fmt.Errorf("reading the host config: %w", err)
	}
	if skipped > 0 {
		return errors.New("a server of the profile has no usable definition")
	}
	for _, s := range servers {
		name := mcphost.NormalizeName(s.Entry.Name)
		req := app.GrantRequest{Server: name, Found: s, Classes: st.classes, Expiry: st.expiry, Project: project, Via: mcp.ActorTTY}
		if _, _, err := trust.Grant(req); err != nil {
			return fmt.Errorf("trusting %s: %w", name, err)
		}
	}
	return nil
}

// scratchTrust is the trust of a scratch machine and what a grant needs.
type scratchTrust struct {
	trust   *app.Trust
	expiry  time.Duration
	classes []string
}

func openScratchTrust(base, home string) (scratchTrust, error) {
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return scratchTrust{}, fmt.Errorf("mcp catalog: %w", err)
	}
	pol, err := mcp.Load(cat)
	if err != nil {
		return scratchTrust{}, fmt.Errorf("mcp defaults: %w", err)
	}
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		return scratchTrust{}, fmt.Errorf("mcphost limits: %w", err)
	}
	dir, err := scratchStateDir(base)
	if err != nil {
		return scratchTrust{}, err
	}
	key, err := mcp.EnsureTrustKey(osfs.FS{}, filepath.Join(dir, app.TrustKeyName), lim.MinKeyBytes)
	if err != nil {
		return scratchTrust{}, fmt.Errorf("trust key: %w", err)
	}
	trust := app.OpenTrust(app.TrustSetup{
		Files: osfs.FS{}, StateDir: dir, Home: home, Key: key, Host: lim, Limits: cat.Limits, Now: now,
	})
	return scratchTrust{trust: trust, expiry: pol.Trust().DefaultExpiry, classes: []string{string(mcp.ClassRead), string(mcp.ClassWrite)}}, nil
}

// scratchStateDir is the state directory the hook finds with the environment
// of the scratch machine, so the records lie where the hook reads them.
func scratchStateDir(base string) (string, error) {
	env := map[string]string{}
	for _, kv := range zaslonguard.Env(base) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	cfg, err := taint.DefaultConfig()
	if err != nil {
		return "", fmt.Errorf("state directory: %w", err)
	}
	return cfg.StateDir(func(k string) string { return env[k] }, runtime.GOOS)
}
