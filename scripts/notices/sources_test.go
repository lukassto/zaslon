package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

const goodSource = `sources:
  - name: demo
    url: https://example.test/demo
    ref: v1.0.0
    spdx: MIT
    copyright: Copyright (c) 2019 Jane Doe
    licence_file: third_party/demo/LICENSE
    taken: rules
    adapted: false
    regenerate: make demo
    locations:
      - path: data/demo.json
        note: converted.
      - path: data/other.json
`

func sourceRoot() fstest.MapFS {
	return fstest.MapFS{
		"s.yml":                    file(goodSource),
		"third_party/demo/LICENSE": file(mitText),
		"data/demo.json":           file("{}"),
		"data/other.json":          file("{}"),
	}
}

func TestLoadSources(t *testing.T) {
	got, err := loadSources(sourceRoot(), "s.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].name != "demo" || got[0].adapted || len(got[0].locations) != 2 || got[0].locations[0].note != "converted." {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadSourcesErrors(t *testing.T) {
	for name, src := range map[string]string{
		"unknown top key": "extra: 1\n",
		"unknown key":     strings.Replace(goodSource, "taken: rules", "taken: rules\n    bogus: 1", 1),
		"missing name":    strings.Replace(goodSource, "  - name: demo\n    url:", "  - url:", 1),
		"missing spdx":    strings.Replace(goodSource, "    spdx: MIT\n", "", 1),
		"bad adapted":     strings.Replace(goodSource, "adapted: false", "adapted: perhaps", 1),
		"no locations":    strings.Split(goodSource, "    locations:")[0],
		"loc no path":     strings.Replace(goodSource, "- path: data/demo.json\n        note: converted.", "- note: x", 1),
		"loc unknown":     strings.Replace(goodSource, "note: converted.", "why: x", 1),
		"bad regenerate":  strings.Replace(goodSource, "regenerate: make demo", "regenerate:\n      - x", 1),
		"bad sources":     "sources: x\n",
		"bad yaml":        "sources:\n  - name: a\n     url: b\n",
	} {
		t.Run(name, func(t *testing.T) {
			fsys := fstest.MapFS{"s.yml": file(src)}
			if _, err := loadSources(fsys, "s.yml"); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	if _, err := loadSources(fstest.MapFS{}, "s.yml"); err == nil {
		t.Fatal("expected a read error")
	}
}

func TestResolveSource(t *testing.T) {
	r := testResolver(t)
	root := sourceRoot()
	ds, err := loadSources(root, "s.yml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.resolveSource(ds[0], root)
	if err != nil || c.spdx != "MIT" || c.version != "v1.0.0" || len(c.usedBy) != 2 {
		t.Fatalf("got %+v, %v", c, err)
	}
	for name, mutate := range map[string]func(*dataSource, fstest.MapFS){
		"missing licence": func(d *dataSource, _ fstest.MapFS) { d.licenceFile = "nope" },
		"wrong spdx":      func(d *dataSource, _ fstest.MapFS) { d.spdx = "ISC" },
		"not allowed":     func(d *dataSource, m fstest.MapFS) { r.cfg.allow = []string{"ISC"} },
		"missing file":    func(d *dataSource, _ fstest.MapFS) { d.locations[0].path = "gone" },
		"forbidden": func(_ *dataSource, m fstest.MapFS) {
			m["third_party/demo/LICENSE"] = file(mitText + "\nGNU General Public License")
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := testResolver(t)
			rr := fstest.MapFS{}
			for k, v := range root {
				rr[k] = v
			}
			d := ds[0]
			d.locations = append([]location(nil), d.locations...)
			mutate(&d, rr)
			if name == "not allowed" {
				r.cfg.allow = []string{"ISC"}
			}
			if _, err := r.resolveSource(d, rr); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
