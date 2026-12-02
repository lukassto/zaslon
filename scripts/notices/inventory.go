package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
)

// listedPackage is the part of `go list -json` output the generator reads.
type listedPackage struct {
	ImportPath string
	Standard   bool
	Imports    []string
	Module     *listedModule
}

type listedModule struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *listedModule
}

// lister returns the packages that target links on one platform, with its
// dependencies. It is an interface so tests run without the go tool.
type lister interface {
	list(ctx context.Context, target string, p platform) ([]listedPackage, error)
}

// goLister runs the go tool in dir.
type goLister struct{ dir string }

func (g goLister) list(ctx context.Context, target string, p platform) ([]listedPackage, error) {
	// The arguments come from the embedded configuration, not from outside.
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", //nolint:gosec // fixed command, arguments from embedded config
		"-json=ImportPath,Standard,Imports,Module", target)
	cmd.Dir = g.dir
	cmd.Env = append(cmd.Environ(), "GOOS="+p.goos, "GOARCH="+p.goarch, "CGO_ENABLED=0", "GOFLAGS=-mod=readonly")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list %s for %s/%s: %w: %s", target, p.goos, p.goarch, err, strings.TrimSpace(stderr.String()))
	}
	return decodePackages(&stdout)
}

func decodePackages(r io.Reader) ([]listedPackage, error) {
	dec := json.NewDecoder(r)
	var out []listedPackage
	for {
		var p listedPackage
		err := dec.Decode(&p)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		out = append(out, p)
	}
}

// linkedModule is a third-party module that some platform links.
type linkedModule struct {
	path, version, dir string
	usedBy             []string
}

// inventory returns the third-party modules linked on any platform, sorted by
// path. usedBy lists the packages of the main module that import the module
// directly, and "via <module>" for modules that only other modules import.
func inventory(ctx context.Context, l lister, c *config) ([]linkedModule, error) {
	found := map[string]*linkedModule{}
	for _, p := range c.platforms {
		for _, target := range c.targets {
			pkgs, err := l.list(ctx, target, p)
			if err != nil {
				return nil, err
			}
			collect(pkgs, found)
		}
	}
	out := make([]linkedModule, 0, len(found))
	for _, m := range found {
		slices.Sort(m.usedBy)
		m.usedBy = slices.Compact(m.usedBy)
		out = append(out, *m)
	}
	slices.SortFunc(out, func(a, b linkedModule) int { return strings.Compare(a.path, b.path) })
	return out, nil
}

func collect(pkgs []listedPackage, found map[string]*linkedModule) {
	owner := map[string]*listedModule{}
	mainPath := ""
	for _, p := range pkgs {
		owner[p.ImportPath] = p.Module
		if p.Module != nil && p.Module.Main {
			mainPath = p.Module.Path
		}
		if !p.Standard && p.Module != nil && !p.Module.Main && found[p.Module.Path] == nil {
			found[p.Module.Path] = &linkedModule{path: p.Module.Path, version: p.Module.Version, dir: p.Module.Dir}
		}
	}
	for _, p := range pkgs {
		importer := importerName(p, mainPath)
		for _, imp := range p.Imports {
			addImporter(found, owner[imp], p.Module, importer)
		}
	}
}

// importerName names a package for the "used by" list: its path inside the main
// module, or the module that it belongs to.
func importerName(p listedPackage, mainPath string) string {
	switch {
	case p.Module == nil:
		return p.ImportPath
	case !p.Module.Main:
		return "via " + p.Module.Path
	}
	name := strings.TrimPrefix(strings.TrimPrefix(p.ImportPath, mainPath), "/")
	if name == "" {
		return "."
	}
	return name
}

func addImporter(found map[string]*linkedModule, dep, from *listedModule, importer string) {
	if dep == nil || dep.Main || (from != nil && from.Path == dep.Path) {
		return
	}
	if m := found[dep.Path]; m != nil {
		m.usedBy = append(m.usedBy, importer)
	}
}
