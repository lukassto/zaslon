package main

import (
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

//go:embed config.yml header.md templates
var assets embed.FS

type platform struct{ goos, goarch string }

type marker struct{ id, phrase string }

type urlRule struct {
	prefix, base string
	segments     int
}

type override struct {
	module string
	files  []string
	spdx   []string
}

// config is the decoded config.yml.
type config struct {
	targets      []string
	platforms    []platform
	outputs      []string
	dataSources  string
	allow        []string
	review       []string
	never        []string
	markers      []marker
	licenceFiles []string
	noticeFiles  []string
	urlRules     []urlRule
	fallbackURL  string
	sourceURLs   map[string]string
	overrides    map[string]override
}

func loadConfig(fsys fs.FS, name string) (*config, error) {
	src, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	root, err := parseYAML(string(src))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	c, err := decodeConfig(root)
	if err != nil {
		return nil, err
	}
	return c, c.validate()
}

func decodeConfig(root *node) (*config, error) {
	err := mapOf(root, "config", "targets", "platforms", "outputs", "data_sources", "allow", "review",
		"never", "markers", "licence_files", "notice_files", "url_rules", "fallback_url", "source_urls", "overrides")
	if err != nil {
		return nil, err
	}
	c := &config{}
	for _, d := range []struct {
		dst *[]string
		key string
	}{
		{&c.targets, "targets"},
		{&c.outputs, "outputs"},
		{&c.allow, "allow"},
		{&c.review, "review"},
		{&c.never, "never"},
		{&c.licenceFiles, "licence_files"},
		{&c.noticeFiles, "notice_files"},
	} {
		if *d.dst, err = stringList(root, d.key, "config"); err != nil {
			return nil, err
		}
	}
	if c.dataSources, err = requiredString(root, "data_sources", "config"); err != nil {
		return nil, err
	}
	if c.fallbackURL, err = requiredString(root, "fallback_url", "config"); err != nil {
		return nil, err
	}
	return c, decodeStructured(root, c)
}

func decodeStructured(root *node, c *config) error {
	plats, err := stringList(root, "platforms", "config")
	if err != nil {
		return err
	}
	for _, p := range plats {
		goos, goarch, ok := strings.Cut(p, "/")
		if !ok || goos == "" || goarch == "" {
			return cfgErr("platforms: %q is not os/arch", p)
		}
		c.platforms = append(c.platforms, platform{goos, goarch})
	}
	if c.markers, err = decodeMarkers(root); err != nil {
		return err
	}
	if c.urlRules, err = decodeURLRules(root); err != nil {
		return err
	}
	if c.sourceURLs, err = decodeSourceURLs(root); err != nil {
		return err
	}
	c.overrides, err = decodeOverrides(root)
	return err
}

func decodeMarkers(root *node) ([]marker, error) {
	items, err := mapList(root, "markers", "config")
	if err != nil {
		return nil, err
	}
	var out []marker
	for _, it := range items {
		if err := mapOf(it, "markers", "id", "phrase"); err != nil {
			return nil, err
		}
		id, err := requiredString(it, "id", "markers")
		if err != nil {
			return nil, err
		}
		phrase, err := requiredString(it, "phrase", "markers")
		if err != nil {
			return nil, err
		}
		out = append(out, marker{id, normalise(phrase)})
	}
	return out, nil
}

func decodeURLRules(root *node) ([]urlRule, error) {
	items, err := mapList(root, "url_rules", "config")
	if err != nil {
		return nil, err
	}
	var out []urlRule
	for _, it := range items {
		if err := mapOf(it, "url_rules", "prefix", "base", "segments"); err != nil {
			return nil, err
		}
		r := urlRule{}
		if r.prefix, err = requiredString(it, "prefix", "url_rules"); err != nil {
			return nil, err
		}
		if r.base, err = requiredString(it, "base", "url_rules"); err != nil {
			return nil, err
		}
		seg, err := requiredString(it, "segments", "url_rules")
		if err != nil {
			return nil, err
		}
		if r.segments, err = strconv.Atoi(seg); err != nil || r.segments < 1 {
			return nil, cfgErr("url_rules.segments: expected a positive number")
		}
		out = append(out, r)
	}
	return out, nil
}

func decodeSourceURLs(root *node) (map[string]string, error) {
	items, err := mapList(root, "source_urls", "config")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, it := range items {
		if err := mapOf(it, "source_urls", "module", "url"); err != nil {
			return nil, err
		}
		mod, err := requiredString(it, "module", "source_urls")
		if err != nil {
			return nil, err
		}
		if out[mod], err = requiredString(it, "url", "source_urls"); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func decodeOverrides(root *node) (map[string]override, error) {
	items, err := mapList(root, "overrides", "config")
	if err != nil {
		return nil, err
	}
	out := map[string]override{}
	for _, it := range items {
		if err := mapOf(it, "overrides", "module", "reason", "files", "spdx"); err != nil {
			return nil, err
		}
		o := override{}
		if o.module, err = requiredString(it, "module", "overrides"); err != nil {
			return nil, err
		}
		if _, err = requiredString(it, "reason", "overrides"); err != nil {
			return nil, err
		}
		if o.files, err = stringList(it, "files", "overrides"); err != nil {
			return nil, err
		}
		if o.spdx, err = stringList(it, "spdx", "overrides"); err != nil {
			return nil, err
		}
		out[o.module] = o
	}
	return out, nil
}

// validate rejects a configuration that would weaken the policy.
func (c *config) validate() error {
	if len(c.targets) == 0 || len(c.platforms) == 0 || len(c.outputs) == 0 || len(c.allow) == 0 {
		return cfgErr("targets, platforms, outputs and allow must not be empty")
	}
	for _, id := range c.allow {
		if c.isNever(id) {
			return cfgErr("allow: %q is a licence that is never allowed", id)
		}
	}
	for _, o := range c.overrides {
		for _, id := range o.spdx {
			if c.isNever(id) {
				return cfgErr("overrides: %q declares %q, which is never allowed", o.module, id)
			}
		}
	}
	return nil
}

func (c *config) isNever(id string) bool {
	return slices.ContainsFunc(c.never, func(p string) bool {
		return strings.HasPrefix(strings.ToLower(id), strings.ToLower(p))
	})
}
