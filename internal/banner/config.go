package banner

// Config is the typed form of data/banner.yaml. Callers may start from
// [DefaultConfig], change fields and pass it to [New].
type Config struct {
	Tagline string       `yaml:"tagline"`
	Colors  ColorsConfig `yaml:"colors"`
	Layout  struct {
		Height int `yaml:"height"`
		Gap    int `yaml:"gap"`
	} `yaml:"layout"`
	Animation struct {
		StepWidth     int `yaml:"step_width"`
		ScanDelayMS   int `yaml:"scan_delay_ms"`
		SettleDelayMS int `yaml:"settle_delay_ms"`
	} `yaml:"animation"`
	Word WordConfig `yaml:"word"`
	Mark MarkConfig `yaml:"mark"`
	Ansi AnsiConfig `yaml:"ansi"`
	Env  EnvConfig  `yaml:"env"`
}

// ColorsConfig is the brand palette as #RRGGBB strings.
type ColorsConfig struct {
	Hero       string   `yaml:"hero"`
	Slate      string   `yaml:"slate"`
	Acid       string   `yaml:"acid"`
	Gradient   []string `yaml:"gradient"`
	OutlineDim float64  `yaml:"outline_dim"`
}

// WordConfig holds the block letters of the wordmark.
type WordConfig struct {
	Solid  string        `yaml:"solid"`
	Glyphs []GlyphConfig `yaml:"glyphs"`
}

// GlyphConfig is one letter as rows of equal width.
type GlyphConfig struct {
	Letter string   `yaml:"letter"`
	Rows   []string `yaml:"rows"`
}

// MarkConfig is the pixel layout of the Quad mark.
type MarkConfig struct {
	Legend map[string]string `yaml:"legend"`
	Empty  string            `yaml:"empty"`
	Moving string            `yaml:"moving"`
	Shift  int               `yaml:"shift"`
	Chars  struct {
		Full   string `yaml:"full"`
		Top    string `yaml:"top"`
		Bottom string `yaml:"bottom"`
	} `yaml:"chars"`
	Rows []string `yaml:"rows"`
}

// AnsiConfig holds the terminal control sequences.
type AnsiConfig struct {
	Reset      string `yaml:"reset"`
	HideCursor string `yaml:"hide_cursor"`
	ShowCursor string `yaml:"show_cursor"`
	TrueColor  struct {
		Prefix    string `yaml:"prefix"`
		Separator string `yaml:"separator"`
		Suffix    string `yaml:"suffix"`
	} `yaml:"truecolor"`
	Color256 struct {
		Prefix string `yaml:"prefix"`
		Suffix string `yaml:"suffix"`
	} `yaml:"color256"`
	Up struct {
		Prefix string `yaml:"prefix"`
		Suffix string `yaml:"suffix"`
	} `yaml:"up"`
}

// EnvConfig names the environment variables and values that select the colour mode.
type EnvConfig struct {
	NoColor         string   `yaml:"no_color"`
	Term            string   `yaml:"term"`
	ColorTerm       string   `yaml:"colorterm"`
	DumbTerm        string   `yaml:"dumb_term"`
	TrueColorValues []string `yaml:"truecolor_values"`
	Color256Marker  string   `yaml:"color256_marker"`
}
