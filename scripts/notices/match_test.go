package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func testMatcher(tb testing.TB) *matcher {
	tb.Helper()
	cfg, err := loadConfig(assets, "config.yml")
	if err != nil {
		tb.Fatal(err)
	}
	m, err := newMatcher(assets, "templates", cfg.markers)
	if err != nil {
		tb.Fatal(err)
	}
	return m
}

const bsd3Go = `Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
`

func TestIdentifyStandardTexts(t *testing.T) {
	m := testMatcher(t)
	apache, err := os.ReadFile("testdata/Apache-2.0.txt")
	if err != nil {
		t.Fatal(err)
	}
	clause3 := "   * Neither the name of Google LLC nor the names of its\ncontributors may be used to endorse or promote products derived from\nthis software without specific prior written permission.\n"
	bsd2 := strings.Replace(bsd3Go, clause3, "", 1)
	isc := "Copyright (c) 2020 Someone\n\nPermission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted, provided that the above\ncopyright notice and this permission notice appear in all copies.\n\nTHE SOFTWARE IS PROVIDED \"AS IS\" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH\nREGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND\nFITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,\nINDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM\nLOSS OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR\nOTHER TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR\nPERFORMANCE OF THIS SOFTWARE.\n"
	mit, err := os.ReadFile("../../internal/secrets/third_party/gitleaks/LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		text string
		want []string
	}{
		"apache":  {string(apache), []string{"Apache-2.0"}},
		"mit":     {string(mit), []string{"MIT"}},
		"bsd3":    {bsd3Go, []string{"BSD-3-Clause"}},
		"bsd2":    {bsd2, []string{"BSD-2-Clause"}},
		"isc":     {isc, []string{"ISC"}},
		"mpl":     {"This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0.", []string{"MPL-2.0"}},
		"two":     {string(mit) + "\n" + bsd3Go, []string{"BSD-3-Clause", "MIT"}},
		"unknown": {"All rights reserved. Do what you want.", nil},
		"empty":   {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, forbidden := m.identify(tc.text)
			if !slices.Equal(got, tc.want) || len(forbidden) != 0 {
				t.Fatalf("identify = %v, %v; want %v", got, forbidden, tc.want)
			}
		})
	}
}

func TestIdentifyForbiddenMarkers(t *testing.T) {
	m := testMatcher(t)
	for text, want := range map[string]string{
		"GNU GENERAL PUBLIC LICENSE Version 3":               "GPL",
		"GNU Affero General Public License":                  "AGPL",
		"Server Side Public License, v 1":                    "SSPL",
		"MIT text plus the Commons Clause License Condition": "Commons-Clause",
		"for non-commercial use only":                        "CC-NC",
		"PolyForm Noncommercial License":                     "PolyForm",
	} {
		if _, forbidden := m.identify(text); !slices.Contains(forbidden, want) {
			t.Errorf("%q: forbidden = %v, want %s", text, forbidden, want)
		}
	}
}

func TestNormalise(t *testing.T) {
	if got := normalise("  1. Hello,\n\t* WORLD (c) 2020 -- x@@y 7 "); got != "hello world c 2020 x@@y" {
		t.Fatalf("got %q", got)
	}
}

func TestNewMatcherErrors(t *testing.T) {
	if _, err := newMatcher(fstest.MapFS{}, "templates", nil); err == nil {
		t.Fatal("expected a missing directory error")
	}
	empty := fstest.MapFS{"t/X/a.txt": {Data: []byte("   ...  ")}}
	if _, err := newMatcher(empty, "t", nil); err == nil {
		t.Fatal("expected an empty template error")
	}
	notDir := fstest.MapFS{"t/file.txt": {Data: []byte("x")}}
	if _, err := newMatcher(notDir, "t", nil); err == nil {
		t.Fatal("expected an error for a file where a directory is expected")
	}
}

func FuzzIdentify(f *testing.F) {
	m := testMatcher(f)
	for _, seed := range []string{bsd3Go, "MIT License", "gnu general public license", "@@ @@", "", "Copyright (c) 2020 x\n\nPermission is hereby granted"} {
		f.Add(seed)
	}
	const prefix = "Copyright (c) 2020 Someone\n\n"
	f.Fuzz(func(t *testing.T, text string) {
		ids, forbidden := m.identify(text)
		if !slices.IsSorted(ids) || !slices.IsSorted(forbidden) || len(slices.Compact(slices.Clone(ids))) != len(ids) {
			t.Fatalf("result not sorted and unique: %v %v", ids, forbidden)
		}
		// Putting a copyright line in front must never hide a licence.
		more, moreForbidden := m.identify(prefix + text)
		for _, id := range ids {
			if !slices.Contains(more, id) {
				t.Fatalf("prefix hid %s", id)
			}
		}
		for _, id := range forbidden {
			if !slices.Contains(moreForbidden, id) {
				t.Fatalf("prefix hid forbidden %s", id)
			}
		}
	})
}
