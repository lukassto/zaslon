package cli

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/trust"
)

const (
	mcpFileName        = "mcp.yml"
	managedMCPFileName = "zaslon-managed-mcp.yml"
	mcpPinsFileName    = "mcp-pins.json"
)

// mcpLayers reads the MCP policy files, lowest first: the user file, the
// project file when a person pinned it (it can only tighten), and the managed
// file. A missing file is no layer, an unreadable one is an error.
func (s shared) mcpLayers(c config.Config) ([]mcp.Layer, error) {
	var layers []mcp.Layer
	add := func(path string, tighten, pinned bool) error {
		data, err := s.FS.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if pinned {
			ok, err := s.mcpProjectPinned(c, path, data)
			if err != nil || !ok {
				return err
			}
		}
		layers = append(layers, mcp.Layer{Name: path, Data: data, Tighten: tighten})
		return nil
	}
	if err := add(filepath.Join(s.configRoot(), mcpFileName), false, false); err != nil {
		return nil, err
	}
	project := filepath.Join(s.projectDir(), filepath.Dir(c.Policy.ProjectFile), mcpFileName)
	if err := add(project, true, true); err != nil {
		return nil, err
	}
	if s.Platform.ManagedConfig != "" {
		if err := add(filepath.Join(filepath.Dir(s.Platform.ManagedConfig), managedMCPFileName), false, false); err != nil {
			return nil, err
		}
	}
	return layers, nil
}

// mcpProjectPinned reports whether the project file counts: only a file whose
// hash a person pinned with `zaslon trust` does.
func (s shared) mcpProjectPinned(c config.Config, path string, data []byte) (bool, error) {
	trustPath, err := s.trustPath(c)
	if err != nil {
		return false, err
	}
	st, err := trust.Open(s.FS, trustPath).Check(path, data)
	return st == trust.Pinned, err
}

// loadMCP builds the policy. An error comes with a nil policy, and the
// evaluator then asks for every MCP tool.
func (s shared) loadMCP(c config.Config, cat *mcp.Catalog) (*mcp.Policy, error) {
	layers, err := s.mcpLayers(c)
	if err != nil {
		return nil, err
	}
	return mcp.Load(cat, layers...)
}

// openMCP wires the MCP hygiene of the hook.
func (s shared) openMCP(c config.Config) (*app.MCP, error) {
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return nil, err
	}
	m := &app.MCP{Catalog: cat}
	if m.Policy, m.Err = s.loadMCP(c, cat); m.Err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(m.Err))
	}
	dir, err := s.stateDir(c)
	if err == nil {
		m.Pins = mcp.OpenPins(s.FS, filepath.Join(dir, mcpPinsFileName), cat.Limits).WithLocker(lazyLocker{})
		if m.Trust, err = s.trustStack(c, cat, m.Policy, false); err != nil {
			s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
		}
	}
	return m, nil
}
