package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// env is everything the generator takes from the outside world.
type env struct {
	root    string
	lister  lister
	modules func(dir string) fs.FS
}

var errStale = errors.New("notices are out of date")

// generate builds the notices file from the module inventory and the data
// sources of the repository in e.root.
func generate(ctx context.Context, e env) (string, *config, error) {
	cfg, err := loadConfig(assets, "config.yml")
	if err != nil {
		return "", nil, err
	}
	m, err := newMatcher(assets, "templates", cfg.markers)
	if err != nil {
		return "", nil, err
	}
	header, err := fs.ReadFile(assets, "header.md")
	if err != nil {
		return "", nil, fmt.Errorf("read header: %w", err)
	}
	root := os.DirFS(e.root)
	sources, err := loadSources(root, cfg.dataSources)
	if err != nil {
		return "", nil, err
	}
	r := &resolver{cfg: cfg, matcher: m}
	mods, err := r.resolveModules(ctx, e)
	if err != nil {
		return "", nil, err
	}
	data, err := r.resolveSources(sources, root)
	if err != nil {
		return "", nil, err
	}
	doc := document{header: string(header), modules: mods, sources: sources, data: data}
	return render(doc), cfg, nil
}

// resolveModules inventories the linked modules and resolves all of them. It
// reports every failing module, not only the first.
func (r *resolver) resolveModules(ctx context.Context, e env) ([]component, error) {
	linked, err := inventory(ctx, e.lister, r.cfg)
	if err != nil {
		return nil, err
	}
	var comps []component
	var errs []error
	for _, m := range linked {
		c, err := r.resolveModule(m, e.modules(m.dir))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		comps = append(comps, c)
	}
	return comps, errors.Join(errs...)
}

func (r *resolver) resolveSources(sources []dataSource, root fs.FS) ([]component, error) {
	var comps []component
	var errs []error
	for _, s := range sources {
		c, err := r.resolveSource(s, root)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		comps = append(comps, c)
	}
	slices.SortFunc(comps, func(a, b component) int { return strings.Compare(a.name, b.name) })
	return comps, errors.Join(errs...)
}

// write stores the notices in every configured output.
func write(root string, outputs []string, text string) error {
	for _, out := range outputs {
		p := filepath.Join(root, out)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			return fmt.Errorf("create directory for %s: %w", out, err)
		}
		//nolint:gosec // the notices are public documents, they are meant to be world readable
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", out, err)
		}
	}
	return nil
}

// verify reports every output that differs from the generated text.
func verify(root string, outputs []string, text string) error {
	var stale []string
	for _, out := range outputs {
		got, err := fs.ReadFile(os.DirFS(root), filepath.ToSlash(out))
		if err != nil || string(got) != text {
			stale = append(stale, out)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("%w: %s (run: go run ./scripts/notices)", errStale, strings.Join(stale, ", "))
	}
	return nil
}
