package main

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedConfigIsValid(t *testing.T) {
	c, err := loadConfig(assets, "config.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.platforms) != 6 || c.platforms[0] != (platform{"linux", "amd64"}) {
		t.Fatalf("platforms: %v", c.platforms)
	}
	if c.sourceURLs["mvdan.cc/sh/v3"] == "" || len(c.urlRules) != 1 || len(c.markers) == 0 {
		t.Fatalf("incomplete config: %+v", c)
	}
}

const minimalConfig = `targets:
  - ./x
platforms:
  - linux/amd64
outputs:
  - OUT.md
data_sources: ds.yml
allow:
  - MIT
never:
  - GPL
  - AGPL
fallback_url: https://example.test/
`

func loadFrom(t *testing.T, src string) (*config, error) {
	t.Helper()
	return loadConfig(fstest.MapFS{"c.yml": {Data: []byte(src)}}, "c.yml")
}

func TestLoadConfigMinimal(t *testing.T) {
	if _, err := loadFrom(t, minimalConfig); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"allow gpl":         {strings.Replace(minimalConfig, "- MIT", "- GPL-3.0-only", 1), "never allowed"},
		"allow lower case":  {strings.Replace(minimalConfig, "- MIT", "- agpl-3.0", 1), "never allowed"},
		"unknown key":       {minimalConfig + "surprise: 1\n", "unknown key"},
		"bad platform":      {strings.Replace(minimalConfig, "linux/amd64", "linux", 1), "not os/arch"},
		"no allow":          {strings.Replace(minimalConfig, "allow:\n  - MIT\n", "", 1), "must not be empty"},
		"no fallback":       {strings.Replace(minimalConfig, "fallback_url: https://example.test/\n", "", 1), "required"},
		"no data sources":   {strings.Replace(minimalConfig, "data_sources: ds.yml\n", "", 1), "required"},
		"bad yaml":          {"a: [x]\n", "unsupported"},
		"allow not a list":  {strings.Replace(minimalConfig, "allow:\n  - MIT\n", "allow: MIT\n", 1), "expected a list"},
		"marker no phrase":  {minimalConfig + "markers:\n  - id: X\n", "required"},
		"marker no id":      {minimalConfig + "markers:\n  - phrase: x\n", "required"},
		"marker unknown":    {minimalConfig + "markers:\n  - id: X\n    phrase: y\n    z: 1\n", "unknown key"},
		"rule no prefix":    {minimalConfig + "url_rules:\n  - base: b\n    segments: 1\n", "required"},
		"rule no base":      {minimalConfig + "url_rules:\n  - prefix: p\n    segments: 1\n", "required"},
		"rule no segments":  {minimalConfig + "url_rules:\n  - prefix: p\n    base: b\n", "required"},
		"rule bad segments": {minimalConfig + "url_rules:\n  - prefix: p\n    base: b\n    segments: 0\n", "positive"},
		"rule unknown":      {minimalConfig + "url_rules:\n  - prefix: p\n    base: b\n    segments: 1\n    q: 1\n", "unknown key"},
		"url no module":     {minimalConfig + "source_urls:\n  - url: u\n", "required"},
		"url no url":        {minimalConfig + "source_urls:\n  - module: m\n", "required"},
		"url unknown":       {minimalConfig + "source_urls:\n  - module: m\n    url: u\n    q: 1\n", "unknown key"},
		"override no mod":   {minimalConfig + "overrides:\n  - reason: r\n", "required"},
		"override no why":   {minimalConfig + "overrides:\n  - module: m\n", "required"},
		"override bad list": {minimalConfig + "overrides:\n  - module: m\n    reason: r\n    files: x\n", "expected a list"},
		"override bad spdx": {minimalConfig + "overrides:\n  - module: m\n    reason: r\n    spdx: x\n", "expected a list"},
		"override never":    {minimalConfig + "overrides:\n  - module: m\n    reason: r\n    spdx:\n      - GPL-2.0\n", "never allowed"},
		"override unknown":  {minimalConfig + "overrides:\n  - module: m\n    reason: r\n    q: 1\n", "unknown key"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loadFrom(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want it to contain %q", err, tc.want)
			}
		})
	}
	if _, err := loadConfig(fstest.MapFS{}, "missing.yml"); err == nil {
		t.Fatal("expected a read error")
	}
	if _, err := loadFrom(t, "a: 1\n   b: 2\n"); err == nil {
		t.Fatal("expected a parse error")
	}
	if _, err := loadFrom(t, "- a\n"); err == nil {
		t.Fatal("expected a not a map error")
	}
}

func TestLoadConfigOverride(t *testing.T) {
	c, err := loadFrom(t, minimalConfig+"overrides:\n  - module: m\n    reason: r\n    files:\n      - L\n    spdx:\n      - MIT\n")
	if err != nil {
		t.Fatal(err)
	}
	if o := c.overrides["m"]; o.files[0] != "L" || o.spdx[0] != "MIT" {
		t.Fatalf("override: %+v", o)
	}
}
