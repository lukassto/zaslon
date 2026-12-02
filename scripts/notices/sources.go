package main

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// location is a file of this repository that holds derived data.
type location struct{ path, note string }

// dataSource is one entry of data-sources.yml.
type dataSource struct {
	name, url, ref, spdx, copyright, licenceFile string
	taken, regenerate                            string
	adapted                                      bool
	locations                                    []location
}

func loadSources(fsys fs.FS, name string) ([]dataSource, error) {
	src, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	root, err := parseYAML(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := mapOf(root, name, "sources"); err != nil {
		return nil, err
	}
	items, err := mapList(root, "sources", name)
	if err != nil {
		return nil, err
	}
	out := make([]dataSource, 0, len(items))
	for i, it := range items {
		ds, err := decodeSource(it, fmt.Sprintf("%s: sources[%d]", name, i))
		if err != nil {
			return nil, err
		}
		out = append(out, ds)
	}
	return out, nil
}

func decodeSource(n *node, ctx string) (dataSource, error) {
	err := mapOf(n, ctx, "name", "url", "ref", "spdx", "copyright", "licence_file", "taken",
		"adapted", "regenerate", "locations")
	if err != nil {
		return dataSource{}, err
	}
	var ds dataSource
	for _, f := range []struct {
		dst *string
		key string
	}{
		{&ds.name, "name"},
		{&ds.url, "url"},
		{&ds.ref, "ref"},
		{&ds.spdx, "spdx"},
		{&ds.copyright, "copyright"},
		{&ds.licenceFile, "licence_file"},
		{&ds.taken, "taken"},
	} {
		if *f.dst, err = requiredString(n, f.key, ctx); err != nil {
			return dataSource{}, err
		}
	}
	if ds.regenerate, err = scalarField(n, "regenerate", ctx); err != nil {
		return dataSource{}, err
	}
	if ds.adapted, err = boolField(n, "adapted", ctx); err != nil {
		return dataSource{}, err
	}
	ds.locations, err = decodeLocations(n, ctx)
	return ds, err
}

func decodeLocations(n *node, ctx string) ([]location, error) {
	items, err := mapList(n, "locations", ctx)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, cfgErr("%s.locations: at least one file is required", ctx)
	}
	out := make([]location, 0, len(items))
	for _, it := range items {
		if err := mapOf(it, ctx+".locations", "path", "note"); err != nil {
			return nil, err
		}
		p, err := requiredString(it, "path", ctx+".locations")
		if err != nil {
			return nil, err
		}
		note, err := scalarField(it, "note", ctx+".locations")
		if err != nil {
			return nil, err
		}
		out = append(out, location{path: p, note: note})
	}
	return out, nil
}

// resolveSource reads the licence text from this repository and checks that it
// is the licence the entry declares, that the licence is allowed and that every
// listed file exists.
func (r *resolver) resolveSource(ds dataSource, root fs.FS) (component, error) {
	raw, err := fs.ReadFile(root, ds.licenceFile)
	if err != nil {
		return component{}, licErr(ds.name, "read licence file: %v", err)
	}
	t := licenceText{file: ds.licenceFile, text: canonical(string(raw))}
	var forbidden []string
	t.ids, forbidden = r.matcher.identify(t.text)
	switch {
	case len(forbidden) > 0:
		return component{}, licErr(ds.name, "%s mentions forbidden licence %s", ds.licenceFile, strings.Join(forbidden, ", "))
	case !slices.Contains(t.ids, ds.spdx):
		return component{}, licErr(ds.name, "%s does not contain the %s text that the entry declares", ds.licenceFile, ds.spdx)
	}
	if err := r.checkAllowed(ds.name, []string{ds.spdx}, []licenceText{t}, false); err != nil {
		return component{}, err
	}
	paths := make([]string, 0, len(ds.locations))
	for _, l := range ds.locations {
		if _, err := fs.Stat(root, l.path); err != nil {
			return component{}, licErr(ds.name, "listed file %s: %v", l.path, err)
		}
		paths = append(paths, l.path)
	}
	return component{
		name: ds.name, version: ds.ref, spdx: ds.spdx, copyright: ds.copyright,
		source: ds.url, usedBy: paths, texts: []licenceText{t},
	}, nil
}
