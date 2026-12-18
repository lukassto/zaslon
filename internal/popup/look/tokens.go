// Package look is the look of the popup: the design tokens (palette, colour
// roles, type scale, spacing, sizes, timings, sound, mark), validated, and the
// JSON the window script and the HTML preview are made from.
package look

// TypeStyle is one entry of the type scale.
type TypeStyle struct {
	Size   int    `toml:"size" json:"size"`
	Line   int    `toml:"line" json:"line"`
	Weight string `toml:"weight" json:"weight"`
	Family string `toml:"family" json:"family"`
}

// ColorRef names a palette colour and, optionally, one of the alpha steps.
type ColorRef struct {
	Ref   string `toml:"ref"`
	Alpha string `toml:"alpha"`
}

// Size is the [size] table.
type Size struct {
	WindowWidth       int     `toml:"window_width"`
	WindowMinHeight   int     `toml:"window_min_height"`
	WindowMaxHeight   int     `toml:"window_max_height"`
	ButtonHeight      int     `toml:"button_height"`
	VerdictRatio      float64 `toml:"verdict_ratio"`
	RowHeight         int     `toml:"row_height"`
	ChipHeight        int     `toml:"chip_height"`
	CodeMaxLines      int     `toml:"code_max_lines"`
	ReasonMaxLines    int     `toml:"reason_max_lines"`
	LearnMaxLines     int     `toml:"learn_max_lines"`
	LearnActionHeight int     `toml:"learn_action_height"`
	BorderWidth       int     `toml:"border_width"`
	WindowTopDivisor  int     `toml:"window_top_divisor"`
	WindowOffset      int     `toml:"window_offset"`
}

// Motion is the [motion] table.
type Motion struct {
	ArmMS             int       `toml:"arm_ms"`
	ArmFadeMS         int       `toml:"arm_fade_ms"`
	ArmOpacity        float64   `toml:"arm_opacity"`
	ArmRestFadeMS     int       `toml:"arm_rest_fade_ms"`
	ArmTraceWidth     float64   `toml:"arm_trace_width"`
	ArmTraceCurve     []float64 `toml:"arm_trace_curve"`
	ArmFillMS         int       `toml:"arm_fill_ms"`
	ArmTraceFadeMS    int       `toml:"arm_trace_fade_ms"`
	ArmHighlightAlpha float64   `toml:"arm_highlight_alpha"`
	ArmHighlightMS    int       `toml:"arm_highlight_ms"`
	ArmHighlightPeak  float64   `toml:"arm_highlight_peak"`
	ArmReducedFadeMS  int       `toml:"arm_reduced_fade_ms"`
	ArmPulseMS        int       `toml:"arm_pulse_ms"`
	ArmPulseScale     float64   `toml:"arm_pulse_scale"`
	ArmPulsePeak      float64   `toml:"arm_pulse_peak"`
	ArmPulseFlash     float64   `toml:"arm_pulse_flash"`
	CountdownVisibleS int       `toml:"countdown_visible_s"`
}

// Animation is the [animation] table. A curve is a cubic bezier (x1, y1, x2, y2).
type Animation struct {
	EnterMS        int       `toml:"enter_ms"`
	EnterRise      int       `toml:"enter_rise"`
	EnterCurve     []float64 `toml:"enter_curve"`
	PressMS        int       `toml:"press_ms"`
	PressScale     float64   `toml:"press_scale"`
	PressDarken    float64   `toml:"press_darken"`
	PressCurve     []float64 `toml:"press_curve"`
	ExitMS         int       `toml:"exit_ms"`
	ExitCurve      []float64 `toml:"exit_curve"`
	PulseMS        int       `toml:"pulse_ms"`
	PulseAmplitude float64   `toml:"pulse_amplitude"`
	PulseCurve     []float64 `toml:"pulse_curve"`
}

// Sound is the [sound] table.
type Sound struct {
	Files         []string `toml:"files"`
	Volume        float64  `toml:"volume"`
	MinGapSeconds int      `toml:"min_gap_seconds"`
	Rotate        bool     `toml:"rotate"`
}
