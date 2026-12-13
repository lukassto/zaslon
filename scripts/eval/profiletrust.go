package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/eval/zaslonguard"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/taint"
)

// trustAll trusts every server the hook starts from the files just written,
// for read and write tools, in the state directory the hook of this scratch
// machine uses. The records come from the code that `zaslon mcp trust` uses
// (app.Trust.Grant) over the same files and the same managed directory the
// hook reads, so they hold the digests the hook computes, and read and write
// tools of these servers run without a question as on the machine of a person
// who trusted them. A server the host does not start for the scratch project
// gets no record, as `zaslon mcp trust --configured` offers none for it: a
// local server of another project, and every non-managed server when a
// managed file exists. A server the host does start but the hook cannot
// resolve is an error, because the run would measure a profile other than
// the one given.
func (pp profilePlacer) trustAll(base, home, project string, cfg hostConfig) error {
	st, err := openScratchTrust(base, home, pp.managedDir)
	if err != nil {
		return err
	}
	servers, _, err := st.trust.Host.Configured(project)
	if err != nil {
		return fmt.Errorf("reading the host config: %w", err)
	}
	found := map[string]bool{}
	for _, s := range servers {
		name := mcphost.NormalizeName(s.Entry.Name)
		found[name] = true
		req := app.GrantRequest{Server: name, Found: s, Classes: st.classes, Expiry: st.expiry, Project: project, Via: mcp.ActorTTY}
		if _, _, err := st.trust.Grant(req); err != nil {
			return fmt.Errorf("trusting %s: %w", name, err)
		}
	}
	for _, name := range startedNames(cfg, project) {
		if !found[mcphost.NormalizeName(name)] {
			return fmt.Errorf("profile server %s: the hook finds no usable definition for it", name)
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

func openScratchTrust(base, home, managedDir string) (scratchTrust, error) {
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
		Files: osfs.FS{}, StateDir: dir, Home: home, ManagedDir: managedDir, Key: key, Host: lim, Limits: cat.Limits, Now: now,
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
