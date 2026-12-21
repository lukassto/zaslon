package conf

import (
	"errors"
	"fmt"
	"slices"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/tomlx"
)

// ErrConfig is returned for a configuration that cannot be loaded or is invalid.
var ErrConfig = errors.New("invalid configuration")

// Load reads the packaged defaults and merges user (the contents of the user
// file, may be empty) over them.
func Load(user []byte) (Config, error) {
	var c Config
	if _, err := tomlx.Load(assets.ConfigTOML, user, &c); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("%w: %w", ErrConfig, err)
	}
	return c, nil
}

func between(name string, v, low, high int) error {
	if v < low || v > high {
		return fmt.Errorf("%s must be between %d and %d", name, low, high)
	}
	return nil
}

func (c Config) validate() error {
	checks := []error{
		between("popup.wait_seconds", c.Popup.WaitSeconds, 1, MaxPopupSeconds),
		between("popup.reminder_max_minutes", c.Popup.ReminderMaxMinutes, 0, MaxReminderMinutes),
		between("popup.first_line_grace_seconds", c.Popup.FirstLineGrace, 1, 60),
		between("popup.start_wait_seconds", c.Popup.StartWait, 1, 120),
		between("popup.hook_timeout_margin_seconds", c.Popup.HookMargin, 0, 120),
		between("popup.log_stderr_chars", c.Popup.LogStderrChars, 0, 2000),
		between("popup.sound_wait_seconds", c.Popup.SoundWaitSeconds, 1, 60),
		between("popup.stack_max", c.Popup.StackMax, 1, 20),
		between("popup.stack_stale_minutes", c.Popup.StackStaleMinutes, 1, 10080),
		between("learn.match_timeout_ms", c.Learn.MatchTimeoutMS, 1, MaxMatchMS),
		between("learn.apply_timeout_ms", c.Learn.ApplyTimeoutMS, 1, MaxApplyMS),
		c.validateReturn(), c.validateCountdown(), c.Hosts.validate(), c.validateDiagnostics(), c.validateDisplay(), c.validateWindows(),
	}
	return errors.Join(checks...)
}

func (c Config) validateReturn() error {
	if c.Popup.ReturnAnswer != "none" && c.Popup.ReturnAnswer != "deny" && c.Popup.ReturnAnswer != "once" {
		return errors.New(`popup.return_answer must be "none", "deny" or "once"`)
	}
	return nil
}

func (c Config) validateCountdown() error {
	switch c.Popup.Countdown {
	case CountdownAlways, CountdownLast, CountdownOff:
		return nil
	}
	return errors.New(`popup.countdown must be "always", "last" or "off"`)
}

func (c Config) validateDiagnostics() error {
	d := c.Diagnostics
	if len(d.ProbeMS) > maxProbes || !slices.IsSorted(d.ProbeMS) || slices.ContainsFunc(d.ProbeMS, func(v int) bool { return v <= 0 }) {
		return errors.New("diagnostics.probe_ms must be positive and ascending")
	}
	return errors.Join(between("diagnostics.probe_timeout_seconds", d.ProbeTimeoutSeconds, 1, 60),
		between("diagnostics.input_log_max", d.InputLogMax, 1, 100000),
		between("diagnostics.run_history", d.RunHistory, 1, 1000),
		between("diagnostics.doctor_runs", d.DoctorRuns, 1, 50))
}

func (c Config) validateDisplay() error {
	d := c.Display
	if d.HeadChars <= 0 || d.TailChars <= 0 || d.HeadChars+d.TailChars > d.TruncateAboveChars {
		return errors.New("display: head_chars and tail_chars must be positive and fit in truncate_above_chars")
	}
	if d.Command != CommandSummary && d.Command != CommandFull && d.Command != CommandBoth {
		return errors.New(`display.command must be "summary", "full" or "both"`)
	}
	return errors.Join(
		between("display.code_collapsed_lines", d.CodeCollapsedLines, 1, 20),
		between("display.review_min_lines", d.ReviewMinLines, 2, 1000),
		between("display.review_header_chars", d.ReviewHeaderChars, 40, 2000),
		between("display.max_outside_paths", d.MaxOutsidePaths, 1, 10),
		between("display.path_max_chars", d.PathMaxChars, 9, 1<<20),
		between("display.shape_label_chars", d.ShapeLabelChars, 8, 1<<20),
		between("display.session_id_chars", d.SessionIDChars, 1, 1<<10),
		between("display.reason_max_chars", d.ReasonMaxChars, 1, 1<<20),
	)
}

func (c Config) validateWindows() error {
	w := c.Windows
	if w.ProjectMinutes > w.ProjectMaxMinutes {
		return errors.New("windows.project_minutes must not exceed windows.project_max_minutes")
	}
	if len(w.OptionsMinutes) > maxOptions {
		return fmt.Errorf("at most %d window options are allowed", maxOptions)
	}
	for _, m := range w.OptionsMinutes {
		if m <= 0 || m > w.MaxMinutes {
			return errors.New("every window option must be between 1 and max_minutes")
		}
	}
	return errors.Join(between("windows.max_minutes", w.MaxMinutes, 1, MaxWindowMinutes),
		between("windows.project_max_minutes", w.ProjectMaxMinutes, 1, MaxWindowMinutes),
		between("windows.project_minutes", w.ProjectMinutes, 1, MaxWindowMinutes))
}
