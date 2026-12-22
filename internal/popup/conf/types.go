// Package conf is the validated behaviour configuration of the popup: the
// packaged defaults with an optional user file merged over them.
package conf

// Safety ceilings that no configuration can raise.
const (
	// MaxWindowMinutes is the hard ceiling for any time permission: 8 hours.
	MaxWindowMinutes = 480
	// MaxPopupSeconds keeps the wait far below the hook timeout.
	MaxPopupSeconds = 300
	// MaxReminderMinutes bounds how long a reminder may stay open.
	MaxReminderMinutes = 120
	// MaxMatchMS is the longest the hook ever waits for a suggestion.
	MaxMatchMS = 2000
	// MaxApplyMS is the longest the window waits for the guard after a click.
	MaxApplyMS = 30000
	maxProbes  = 8
	maxOptions = 2
)

// Values of popup.countdown.
const (
	CountdownAlways = "always"
	CountdownLast   = "last"
	CountdownOff    = "off"
)

// Popup is the [popup] table.
type Popup struct {
	WaitSeconds          int    `toml:"wait_seconds"`
	Countdown            string `toml:"countdown"`
	Reminder             bool   `toml:"reminder"`
	ReminderMaxMinutes   int    `toml:"reminder_max_minutes"`
	OpenSession          bool   `toml:"open_session"`
	FirstLineGrace       int    `toml:"first_line_grace_seconds"`
	StartWait            int    `toml:"start_wait_seconds"`
	HookMargin           int    `toml:"hook_timeout_margin_seconds"`
	NotifyOnWindowAllow  bool   `toml:"notify_on_window_allow"`
	NotifyOnProjectAllow bool   `toml:"notify_on_project_allow"`
	ReturnAnswer         string `toml:"return_answer"`
	LogStderrChars       int    `toml:"log_stderr_chars"`
	SoundWaitSeconds     int    `toml:"sound_wait_seconds"`
	StackMax             int    `toml:"stack_max"`
	StackStaleMinutes    int    `toml:"stack_stale_minutes"`
}

// Diagnostics is the [diagnostics] table.
type Diagnostics struct {
	ProbeMS             []int `toml:"probe_ms"`
	ProbeTimeoutSeconds int   `toml:"probe_timeout_seconds"`
	InputLogMax         int   `toml:"input_log_max"`
	RunHistory          int   `toml:"run_history"`
	DoctorRuns          int   `toml:"doctor_runs"`
}

// Display is the [display] table.
type Display struct {
	TruncateAboveChars int      `toml:"truncate_above_chars"`
	HeadChars          int      `toml:"head_chars"`
	TailChars          int      `toml:"tail_chars"`
	SessionIDChars     int      `toml:"session_id_chars"`
	MaxOutsidePaths    int      `toml:"max_outside_paths"`
	IgnorePaths        []string `toml:"ignore_paths"`
	ShapeLabelChars    int      `toml:"shape_label_chars"`
	ReasonMaxChars     int      `toml:"reason_max_chars"`
	PathMaxChars       int      `toml:"path_max_chars"`
	// Command is how a long command is shown: "summary", "full" or "both".
	Command string `toml:"command"`
	// CodeCollapsedLines is how many lines the collapsed review box shows at
	// most, besides the dangerous ones, which are never left out.
	CodeCollapsedLines int `toml:"code_collapsed_lines"`
	// CodeHighlight turns on the quiet syntax colouring of the review box.
	CodeHighlight bool `toml:"code_highlight"`
	// ReviewMinLines is the shortest command (in lines) that gets a summary.
	ReviewMinLines int `toml:"review_min_lines"`
	// ReviewHeaderChars is the length the summary header aims at.
	ReviewHeaderChars int `toml:"review_header_chars"`
}

// Command views of [display] command.
const (
	CommandSummary = "summary"
	CommandFull    = "full"
	CommandBoth    = "both"
)

// Windows is the [windows] table.
type Windows struct {
	OptionsMinutes    []int `toml:"options_minutes"`
	MaxMinutes        int   `toml:"max_minutes"`
	ProjectMinutes    int   `toml:"project_minutes"`
	ProjectMaxMinutes int   `toml:"project_max_minutes"`
}
