package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func testResolver(tb testing.TB) *resolver {
	tb.Helper()
	cfg, err := loadConfig(assets, "config.yml")
	if err != nil {
		tb.Fatal(err)
	}
	return &resolver{cfg: cfg, matcher: testMatcher(tb)}
}

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

const mitText = `MIT License

Copyright (c) 2019 Jane Doe

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

func TestResolveModuleMIT(t *testing.T) {
	r := testResolver(t)
	fsys := fstest.MapFS{"LICENSE": file(mitText), "NOTICE": file("Copyright 2011 Notice Corp\r\n"), "main.go": file("package x")}
	c, err := r.resolveModule(linkedModule{path: "github.com/jane/x/v2", version: "v2.1.0", usedBy: []string{"internal/a"}}, fsys)
	if err != nil {
		t.Fatal(err)
	}
	if c.spdx != "MIT" || c.source != "https://github.com/jane/x" || len(c.texts) != 2 {
		t.Fatalf("component: %+v", c)
	}
	if c.copyright != "Copyright (c) 2019 Jane Doe; Copyright 2011 Notice Corp" {
		t.Fatalf("copyright: %q", c.copyright)
	}
	if strings.Contains(c.texts[1].text, "\r") || c.texts[1].ids != nil {
		t.Fatalf("notice text: %+v", c.texts[1])
	}
}

func TestResolveModuleFailures(t *testing.T) {
	r := testResolver(t)
	for name, tc := range map[string]struct {
		fsys fstest.MapFS
		want string
	}{
		"no file":       {fstest.MapFS{"main.go": file("x")}, "no licence file"},
		"only notice":   {fstest.MapFS{"NOTICE": file("x")}, "no licence file"},
		"unknown":       {fstest.MapFS{"LICENSE": file("Do what you want.")}, "cannot identify"},
		"gpl":           {fstest.MapFS{"COPYING": file("GNU GENERAL PUBLIC LICENSE Version 3")}, "forbidden licence GPL"},
		"mpl review":    {fstest.MapFS{"LICENSE": file("Mozilla Public License Version 2.0\n")}, "needs a human review"},
		"mit plus junk": {fstest.MapFS{"LICENSE": file(mitText), "LICENSE.extra": file("proprietary")}, "cannot identify the licence in LICENSE.extra"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := r.resolveModule(linkedModule{path: "ex.test/m"}, tc.fsys)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveModuleNotAllowed(t *testing.T) {
	r := testResolver(t)
	r.cfg.allow = []string{"Apache-2.0"}
	_, err := r.resolveModule(linkedModule{path: "ex.test/m"}, fstest.MapFS{"LICENSE": file(mitText)})
	if err == nil || !strings.Contains(err.Error(), "MIT is not on the allow-list") {
		t.Fatalf("got %v", err)
	}
}

func TestResolveModuleOverride(t *testing.T) {
	r := testResolver(t)
	r.cfg.overrides = map[string]override{
		"ex.test/m": {module: "ex.test/m", files: []string{"docs/TERMS.txt"}, spdx: []string{"MIT"}},
		"ex.test/g": {module: "ex.test/g", spdx: []string{"MIT"}},
	}
	fsys := fstest.MapFS{"docs/TERMS.txt": file("Copyright 2020 A\nFree for all.")}
	c, err := r.resolveModule(linkedModule{path: "ex.test/m"}, fsys)
	if err != nil || c.spdx != "MIT" {
		t.Fatalf("got %+v, %v", c, err)
	}
	if _, err := r.resolveModule(linkedModule{path: "ex.test/m"}, fstest.MapFS{}); err == nil {
		t.Fatal("expected a read error for a missing override file")
	}
	// Declared identifiers skip matching, but the allow-list still applies.
	r.cfg.allow = []string{"ISC"}
	if _, err := r.resolveModule(linkedModule{path: "ex.test/m"}, fsys); err == nil {
		t.Fatal("expected the allow-list to apply to declared identifiers")
	}
	// An override without files still searches for them.
	r.cfg.allow = []string{"MIT"}
	if _, err := r.resolveModule(linkedModule{path: "ex.test/g"}, fstest.MapFS{"LICENSE": file("x")}); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverErrors(t *testing.T) {
	r := testResolver(t)
	if _, err := r.discover(fstest.MapFS{}); err == nil {
		t.Fatal("expected an error for an empty directory")
	}
}

func TestSourceURL(t *testing.T) {
	r := testResolver(t)
	for in, want := range map[string]string{
		"github.com/a/b/v3":    "https://github.com/a/b",
		"github.com/a":         "https://github.com/a",
		"mvdan.cc/sh/v3":       "https://github.com/mvdan/sh",
		"golang.org/x/sys":     "https://pkg.go.dev/golang.org/x/sys",
		"go.yaml.in/yaml/v3":   "https://github.com/yaml/go-yaml",
		"github.com/a/b/c/d/e": "https://github.com/a/b",
	} {
		if got := r.sourceURL(in); got != want {
			t.Errorf("sourceURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCopyrightLines(t *testing.T) {
	texts := []licenceText{
		{text: "Copyright (c) 2016, Daniel\nCopyright (c) 2016, Daniel\nCopyright [yyyy] [name of copyright owner]\ncopyright notice"},
		{text: "COPYRIGHT © 2020 Bob\nCopyright 2011-2016 Canonical Ltd."},
	}
	want := "Copyright (c) 2016, Daniel; COPYRIGHT © 2020 Bob; Copyright 2011-2016 Canonical Ltd."
	if got := copyrightLines(texts); got != want {
		t.Fatalf("got %q", got)
	}
	if got := copyrightLines(nil); got != "not stated in the licence file" {
		t.Fatalf("got %q", got)
	}
}

func TestCanonical(t *testing.T) {
	if got := canonical("\n\na  \r\nb\t\n\n"); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
}
