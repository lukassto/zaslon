package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/ui"
)

// themeFile is theme.yml in the config directory. Keys are the semantic token
// names of ui/tokens.manifest.json, so one list of names serves the CSS, the
// editor and this check.
type themeFile struct {
	Preset  string                       `yaml:"preset,omitempty"`
	Mode    string                       `yaml:"mode,omitempty"`
	Density string                       `yaml:"density,omitempty"`
	Motion  string                       `yaml:"motion,omitempty"`
	AppName string                       `yaml:"app_name,omitempty"`
	Tokens  map[string]map[string]string `yaml:"tokens,omitempty"`
}

type manifest struct {
	Themes   []string `json:"themes"`
	Semantic []string `json:"semantic"`
}

func loadManifest() (manifest, error) {
	var m manifest
	raw, err := ui.Files.ReadFile("tokens.manifest.json")
	if err != nil {
		return m, fmt.Errorf("uiapp: token manifest: %w", err)
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("uiapp: token manifest: %w", err)
	}
	return m, nil
}

func (b *Backend) readTheme() (themeFile, error) {
	var t themeFile
	raw, err := b.deps.Files.ReadFile(filepath.Join(b.deps.Paths.ConfigDir, b.cfg.ThemeFile))
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if err := yaml.Unmarshal(raw, &t); err != nil {
		return t, fmt.Errorf("uiapp: theme file: %w", err)
	}
	return t, nil
}

func themeOf(t themeFile) uiapi.Theme {
	out := uiapi.Theme{Preset: t.Preset, Mode: t.Mode, Density: t.Density, Motion: t.Motion, AppName: t.AppName}
	if len(t.Tokens) > 0 {
		out.Tokens = &uiapi.ModeTokens{Dark: t.Tokens["dark"], Light: t.Tokens["light"]}
	}
	return out
}

// checkTheme rejects names that are not semantic tokens and values that could
// carry anything but a plain CSS value: no url(), no @import, no braces or
// semicolons, and a length cap.
func (b *Backend) checkTheme(t uiapi.Theme) error {
	m, err := loadManifest()
	if err != nil {
		return uiapi.Fail(uiapi.CodeInternal, "the token manifest is missing")
	}
	if err := b.checkLook(t, m); err != nil {
		return err
	}
	if t.Tokens == nil {
		return nil
	}
	for _, set := range []map[string]string{t.Tokens.Dark, t.Tokens.Light} {
		if err := b.checkTokens(set, m); err != nil {
			return err
		}
	}
	return nil
}

// checkLook checks the named choices of a theme.
func (b *Backend) checkLook(t uiapi.Theme, m manifest) error {
	s := b.cfg.Settings
	bad := func(msg string) error { return uiapi.Fail(uiapi.CodeBadRequest, msg) }
	switch {
	case notIn(t.Mode, s.Modes), notIn(t.Density, s.Densities), notIn(t.Motion, s.Motions):
		return bad("unknown mode, density or motion")
	case notIn(t.Preset, m.Themes):
		return bad("unknown preset")
	case len(t.AppName) > s.AppNameMax:
		return bad("the app name is too long")
	}
	return nil
}

// notIn says whether a set value is outside the allowed ones. An empty value is not set.
func notIn(v string, allowed []string) bool { return v != "" && !slices.Contains(allowed, v) }

func (b *Backend) checkTokens(set map[string]string, m manifest) error {
	s := b.cfg.Settings
	if len(set) > s.MaxTokens {
		return uiapi.Fail(uiapi.CodeBadRequest, "too many tokens")
	}
	for k, v := range set {
		if !slices.Contains(m.Semantic, k) || len(v) > s.MaxValueBytes || unsafeValue(v) {
			return uiapi.Fail(uiapi.CodeBadRequest, "the token "+k+" or its value is not allowed")
		}
	}
	return nil
}

// unsafeValue says whether a CSS value could do more than name a colour or a size.
func unsafeValue(v string) bool {
	low := strings.ToLower(v)
	return strings.ContainsAny(v, "{};\\\"'<>") || strings.Contains(low, "url(") || strings.Contains(low, "@import") || strings.Contains(low, "/*") || strings.Contains(low, "expression")
}

// ThemeCSS is /theme.css: a :root block for the dark (default) tokens and one
// per mode selector, loaded after tokens.css. An unreadable or invalid theme
// file yields an empty sheet, never an error page.
func (b *Backend) ThemeCSS(context.Context) (string, error) {
	t, err := b.readTheme()
	if err != nil || b.checkTheme(themeOf(t)) != nil {
		return "/* no theme */\n", nil //nolint:nilerr // a broken theme must not break the page
	}
	var sb strings.Builder
	for _, blk := range []struct{ sel, mode string }{{":root", "dark"}, {`[data-theme="light"]`, "light"}} {
		set := t.Tokens[blk.mode]
		if len(set) == 0 {
			continue
		}
		keys := make([]string, 0, len(set))
		for k := range set {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		sb.WriteString(blk.sel + " {\n")
		for _, k := range keys {
			sb.WriteString("  " + k + ": " + set[k] + ";\n")
		}
		sb.WriteString("}\n")
	}
	if sb.Len() == 0 {
		return "/* no theme */\n", nil
	}
	return sb.String(), nil
}

// ThemePresets lists the presets of the token manifest.
func (b *Backend) ThemePresets(context.Context) (uiapi.ThemePresets, error) {
	m, err := loadManifest()
	if err != nil {
		return uiapi.ThemePresets{}, uiapi.Fail(uiapi.CodeInternal, "the token manifest is missing")
	}
	out := uiapi.ThemePresets{Presets: []uiapi.ThemePreset{}}
	for _, n := range m.Themes {
		mode := "dark"
		if strings.HasSuffix(n, "light") {
			mode = "light"
		}
		out.Presets = append(out.Presets, uiapi.ThemePreset{ID: n, Label: n, Modes: []string{mode}})
	}
	return out, nil
}
