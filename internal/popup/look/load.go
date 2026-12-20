package look

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/tomlx"
)

// ErrTokens is returned for tokens that cannot be loaded or are invalid.
var ErrTokens = errors.New("invalid tokens")

var (
	hex6      = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	soundName = regexp.MustCompile(`^([A-Za-z0-9 _./-]*|/[^\x00-\x1f]+)$`)
)

// Load reads the packaged tokens and merges user (the contents of the user
// file, may be empty) over them.
func Load(user []byte) (*Tokens, error) {
	var t Tokens
	table, err := tomlx.Load(assets.TokensTOML, user, &t)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTokens, err)
	}
	t.table = table
	if err := t.validate(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTokens, err)
	}
	return &t, nil
}

func (t *Tokens) validate() error {
	return errors.Join(
		t.validateColors(), t.validateType(), t.validateSizes(), t.validateTimes(),
		t.validateSound(), t.validateBrand(), t.validateMark(), t.validateWordmark(),
	)
}

func missing(group string, want []string, have func(string) bool) error {
	for _, name := range want {
		if !have(name) {
			return fmt.Errorf("%s.%s is missing", group, name)
		}
	}
	return nil
}

var (
	paletteNames = []string{"orchid", "orchid_glow", "slate", "ink", "paper", "void", "void_lift", "acid", "white"} //nolint:gochecknoglobals // read-only table, never modified
	alphaNames   = []string{"a64", "a45", "a30", "a25", "a08", "footer_brand"}                                      //nolint:gochecknoglobals // read-only table, never modified
	roleNames    = []string{                                                                                        //nolint:gochecknoglobals // read-only table, never modified
		"surface", "border", "text", "text_secondary", "text_tertiary", "command_bg", "review_head_bg", "button_border",
		"button_border_hover", "primary_fill", "primary_text", "primary_text_dim", "highlight",
		"chip_fill", "chip_text", "band", "band_text", "band_mark", "strip", "strip_brand", "brand_line",
	}
	typeNames = []string{ //nolint:gochecknoglobals // read-only table, never modified
		"action", "project", "path", "branch", "check", "code", "code_strong", "review_head", "review_head_strong", "label", "label_primary",
		"row_quiet", "sublabel", "keycap", "caption", "brand", "chip",
	}
)

func (t *Tokens) validateColors() error {
	errs := []error{
		missing("palette", paletteNames, func(n string) bool { _, ok := t.Palette[n]; return ok }),
		missing("alpha", alphaNames, func(n string) bool { _, ok := t.Alpha[n]; return ok }),
		missing("color", roleNames, func(n string) bool { _, ok := t.Color[n]; return ok }),
		t.validateColorValues(),
		t.validateColorRefs(),
	}
	if len(t.Palette) != len(paletteNames) || len(t.Alpha) != len(alphaNames) || len(t.Color) != len(roleNames) {
		errs = append(errs, errors.New("palette, alpha or color has unknown entries"))
	}
	return errors.Join(errs...)
}

func (t *Tokens) validateColorValues() error {
	var errs []error
	for name, v := range t.Palette {
		if !hex6.MatchString(v) {
			errs = append(errs, fmt.Errorf("palette.%s must be #RRGGBB", name))
		}
	}
	for name, v := range t.Alpha {
		if v <= 0 || v >= 1 {
			errs = append(errs, fmt.Errorf("alpha.%s must be between 0 and 1", name))
		}
	}
	return errors.Join(errs...)
}

func (t *Tokens) validateColorRefs() error {
	var errs []error
	for name, r := range t.Color {
		if _, ok := t.Palette[r.Ref]; !ok {
			errs = append(errs, fmt.Errorf("color.%s names an unknown palette colour", name))
		}
		if _, ok := t.Alpha[r.Alpha]; r.Alpha != "" && !ok {
			errs = append(errs, fmt.Errorf("color.%s names an unknown alpha", name))
		}
	}
	return errors.Join(errs...)
}

const (
	maxFontSizes   = 5
	maxFontWeights = 2
	grid           = 4
)

func (t *Tokens) validateType() error {
	errs := []error{missing("typography", typeNames, func(n string) bool { _, ok := t.Typography[n]; return ok })}
	sizes, weights := map[int]bool{}, map[string]bool{}
	for name, s := range t.Typography {
		sizes[s.Size], weights[s.Weight] = true, true
		if badFace(s) {
			errs = append(errs, fmt.Errorf("typography.%s is invalid", name))
		}
	}
	if len(sizes) > maxFontSizes || len(weights) > maxFontWeights {
		errs = append(errs, errors.New("at most five font sizes and two weights are allowed"))
	}
	for _, v := range []int{t.Space.S1, t.Space.S2, t.Space.S3, t.Space.S4, t.Space.S5} {
		if v <= 0 || v%grid != 0 {
			errs = append(errs, fmt.Errorf("space values must be positive multiples of %d", grid))
		}
	}
	return errors.Join(errs...)
}

// badFace reports a type style with an impossible size, line, weight or family.
func badFace(s TypeStyle) bool {
	okWeight := s.Weight == "regular" || s.Weight == "semibold"
	okFamily := s.Family == "system" || s.Family == "mono"
	return s.Size <= 0 || s.Line < s.Size || !okWeight || !okFamily
}

func inRange(name string, v, low, high int) error {
	if v < low || v > high {
		return fmt.Errorf("size.%s must be between %d and %d", name, low, high)
	}
	return nil
}

func (t *Tokens) validateSizes() error {
	s := t.Size
	errs := []error{
		inRange("window_width", s.WindowWidth, 360, 1200),
		inRange("button_height", s.ButtonHeight, 20, 1<<12),
		inRange("row_height", s.RowHeight, 20, 1<<12),
		inRange("code_max_lines", s.CodeMaxLines, 1, 40),
		inRange("reason_max_lines", s.ReasonMaxLines, 1, 10),
		inRange("learn_max_lines", s.LearnMaxLines, 1, 10),
		inRange("learn_action_height", s.LearnActionHeight, 20, 1<<12),
		inRange("window_top_divisor", s.WindowTopDivisor, 2, 10),
		inRange("window_offset", s.WindowOffset, 1, 200),
	}
	if s.WindowMinHeight <= 0 || s.WindowMinHeight > s.WindowMaxHeight {
		errs = append(errs, errors.New("size.window_min_height must be positive and not exceed window_max_height"))
	}
	if s.VerdictRatio < 1 || s.VerdictRatio > 3 {
		errs = append(errs, errors.New("size.verdict_ratio must be between 1 and 3"))
	}
	return errors.Join(errs...)
}

// maxArmMS is the ceiling of the arming delay: a window must never stay
// unanswerable for long.
const maxArmMS = 5000

func (t *Tokens) validateTimes() error {
	m, a := t.Motion, t.Animation
	errs := []error{}
	if m.ArmMS < 0 || m.ArmMS > maxArmMS || outsideUnit(m.ArmOpacity) {
		errs = append(errs, errors.New("motion.arm_ms or arm_opacity is out of range"))
	}
	if m.ArmTraceWidth <= 0 || m.ArmFillMS <= 0 || m.ArmTraceFadeMS <= 0 || m.ArmRestFadeMS <= 0 || m.ArmHighlightMS <= 0 ||
		m.ArmReducedFadeMS <= 0 || m.ArmPulseMS <= 0 || m.ArmPulseScale <= 0 || m.ArmPulseScale > 1 ||
		outsideUnit(m.ArmHighlightAlpha) || outsideUnit(m.ArmHighlightPeak) || outsideUnit(m.ArmPulsePeak) || outsideUnit(m.ArmPulseFlash) {
		errs = append(errs, errors.New("motion.arm_* trace, fade, highlight or pulse values are out of range"))
	}
	if a.PulseMS <= 0 || a.PressScale <= 0 || a.PressScale > 1 || outsideUnit(a.PressDarken) {
		errs = append(errs, errors.New("animation press or pulse values are out of range"))
	}
	errs = append(errs, validateCurves(map[string][]float64{"animation.enter_curve": a.EnterCurve, "animation.press_curve": a.PressCurve, "animation.exit_curve": a.ExitCurve, "animation.pulse_curve": a.PulseCurve, "motion.arm_trace_curve": m.ArmTraceCurve}))
	return errors.Join(errs...)
}

func validateCurves(curves map[string][]float64) error {
	var errs []error
	for name, c := range curves {
		if len(c) != 4 || outsideUnit(c[0]) || outsideUnit(c[2]) {
			errs = append(errs, fmt.Errorf("%s needs four numbers with x values between 0 and 1", name))
		}
	}
	return errors.Join(errs...)
}

// outsideUnit reports a value outside 0 to 1.
func outsideUnit(v float64) bool { return v < 0 || v > 1 }

const maxSounds = 8

func (t *Tokens) validateSound() error {
	s := t.Sound
	if len(s.Files) > maxSounds || s.Volume < 0 || s.Volume > 1 || s.MinGapSeconds < 0 {
		return errors.New("sound: files, volume or min_gap_seconds is out of range")
	}
	for _, name := range s.Files {
		if len(name) > 512 || !soundName.MatchString(name) || hasDotDot(name) {
			return fmt.Errorf("sound name %q is not allowed", name)
		}
	}
	return nil
}

func hasDotDot(name string) bool {
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '/' {
			if name[start:i] == ".." {
				return true
			}
			start = i + 1
		}
	}
	return false
}
