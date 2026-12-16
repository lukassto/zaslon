package uiapp

import (
	"context"
	"path/filepath"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// uiFile is ui.yml in the config directory: the settings of the dashboard itself.
type uiFile struct {
	IdleTimeoutMinutes int    `yaml:"idle_timeout_minutes,omitempty"`
	LogLevel           string `yaml:"log_level,omitempty"`
	Language           string `yaml:"language,omitempty"`
	DefaultRangeDays   int    `yaml:"default_range_days,omitempty"`
}

func (b *Backend) readUI() uiFile {
	var f uiFile
	if raw, err := b.deps.Files.ReadFile(filepath.Join(b.deps.Paths.ConfigDir, b.cfg.SettingsFile)); err == nil {
		_ = yaml.Unmarshal(raw, &f)
	}
	return f
}

// Settings reads the dashboard settings, the theme and the limits of the guard.
// The limits come from the embedded defaults of the guard and are read-only
// here: the guard config and the managed file own them.
func (b *Backend) Settings(context.Context) (uiapi.Settings, error) {
	f, s := b.readUI(), b.cfg.Settings
	out := uiapi.Settings{
		IdleTimeoutMinutes: pick(f.IdleTimeoutMinutes, s.IdleTimeoutMinutes), DefaultRangeDays: pick(f.DefaultRangeDays, s.DefaultRangeDays),
		LogLevel: orDefault(f.LogLevel, s.LogLevel), Language: b.language(f.Language), Fields: b.fields(),
		About: uiapi.AboutInfo{Version: b.deps.Version, StateDir: b.deps.Paths.StateDir, AuditFile: b.deps.Paths.AuditFile, ConfigDir: b.deps.Paths.ConfigDir, PolicyFile: b.deps.Paths.PolicyFile},
	}
	if t, err := b.readTheme(); err == nil {
		out.Theme = themeOf(t)
	}
	if _, err := b.deps.Files.ReadFile(b.logoPath()); err == nil {
		out.Logo = uiapi.LogoInfo{Present: true, Name: filepath.Base(b.logoPath())}
	}
	return out, nil
}

// language is the saved choice, or the default when ui.yml holds none or one
// this build no longer offers, so a stale file never blocks the page.
func (b *Backend) language(saved string) string {
	if slices.Contains(b.cfg.Settings.Languages, saved) {
		return saved
	}
	return b.cfg.Settings.Language
}

func pick(v, d int) int {
	if v > 0 {
		return v
	}
	return d
}

func (b *Backend) fields() map[string]uiapi.SettingValue {
	out := map[string]uiapi.SettingValue{}
	set := func(name string, v any) { out[name] = uiapi.SettingValue{Value: v, Source: "default", Writable: false} }
	if ac := b.deps.ApprovalCfg; ac.Release.Expiry.Default > 0 {
		set("release_default_seconds", int(ac.Release.Expiry.Default/time.Second))
		set("release_max_seconds", int(ac.Release.Expiry.Max/time.Second))
	}
	if lc, err := learn.DefaultConfig(); err == nil {
		set("learn_min_runs", lc.MinCount)
		set("learn_min_days", lc.MinDistinctDays)
		set("learn_window_days", lc.WindowDays)
	}
	if pc, err := presence.DefaultConfig(); err == nil {
		set("presence_grace_seconds", int(pc.Grace.Default/time.Second))
		set("presence_required", pc.Required)
	}
	return out
}

// SaveSettings writes ui.yml and theme.yml after the proof of presence. Fields
// of the guard are read-only here: a save that names one is refused.
func (b *Backend) SaveSettings(ctx context.Context, who *uiapi.Actor, in uiapi.SettingsSave) (uiapi.Settings, error) {
	if err := b.checkSave(in); err != nil {
		return uiapi.Settings{}, err
	}
	if err := b.deps.Prover.Prove(ctx, who, "change the dashboard settings"); err != nil {
		return uiapi.Settings{}, err
	}
	f := b.readUI()
	f.IdleTimeoutMinutes = pick(in.IdleTimeoutMinutes, f.IdleTimeoutMinutes)
	f.DefaultRangeDays = pick(in.DefaultRangeDays, f.DefaultRangeDays)
	f.LogLevel = orDefault(in.LogLevel, f.LogLevel)
	f.Language = orDefault(in.Language, f.Language)
	if err := b.writeYAML(b.cfg.SettingsFile, f); err != nil {
		return uiapi.Settings{}, err
	}
	if in.Theme != nil {
		if err := b.writeYAML(b.cfg.ThemeFile, themeFileOf(*in.Theme)); err != nil {
			return uiapi.Settings{}, err
		}
	}
	b.auditChange("settings_save")
	return b.Settings(ctx)
}

func (b *Backend) checkSave(in uiapi.SettingsSave) error {
	switch {
	case len(in.Fields) > 0:
		return uiapi.Fail(uiapi.CodeRefused, "the limits of the guard are set in the guard config, not here")
	case in.LogLevel != "" && !slices.Contains([]string{"error", "warn", "info", "debug"}, in.LogLevel):
		return uiapi.Fail(uiapi.CodeBadRequest, "unknown log level")
	case in.Language != "" && !slices.Contains(b.cfg.Settings.Languages, in.Language):
		return uiapi.Fail(uiapi.CodeBadRequest, "unknown language")
	case in.Theme != nil:
		return b.checkTheme(*in.Theme)
	}
	return nil
}

func themeFileOf(th uiapi.Theme) themeFile {
	t := themeFile{Preset: th.Preset, Mode: th.Mode, Density: th.Density, Motion: th.Motion, AppName: th.AppName}
	if tk := th.Tokens; tk != nil {
		t.Tokens = map[string]map[string]string{"dark": tk.Dark, "light": tk.Light}
	}
	return t
}

func (b *Backend) writeYAML(name string, v any) error {
	raw, err := yaml.Marshal(v)
	if err != nil {
		return uiapi.Fail(uiapi.CodeInternal, "the file could not be encoded")
	}
	if err := b.deps.Files.WriteFile(filepath.Join(b.deps.Paths.ConfigDir, name), raw, b.cfg.PolicyFileMode); err != nil {
		return uiapi.Fail(uiapi.CodeUnavailable, "the file could not be written")
	}
	return nil
}

// auditChange records a change that the guard commands do not record. The log
// holds the event name and who confirmed, never a value.
func (b *Backend) auditChange(event string) {
	if b.deps.Audit != nil {
		if err := b.deps.Audit(event); err != nil {
			b.logf("audit_failed", "error_class", "append")
		}
	}
}
