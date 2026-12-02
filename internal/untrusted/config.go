package untrusted

// Config is the typed form of data/patterns.yaml. Callers may start from
// [DefaultConfig], change fields and pass it to [New].
type Config struct {
	Comment      string   `yaml:"comment"`
	Instructions []string `yaml:"instructions"`
	Image        Pattern  `yaml:"image"`
	Blob         Pattern  `yaml:"blob"`
	Invisible    struct {
		Hidden           [][2]int `yaml:"hidden"`
		HiddenAfterStart [][2]int `yaml:"hidden_after_start"`
		Bidi             [][2]int `yaml:"bidi"`
		Allowed          [][2]int `yaml:"allowed"`
		HiddenCategories []string `yaml:"hidden_categories"`
		HiddenRuns       struct {
			Min    int      `yaml:"min"`
			Ranges [][2]int `yaml:"ranges"`
		} `yaml:"hidden_runs"`
	} `yaml:"invisible"`
	Escape struct {
		Prefix string `yaml:"prefix"`
		Suffix string `yaml:"suffix"`
	} `yaml:"escape"`
	Codes struct {
		Max      int    `yaml:"max"`
		Prefix   string `yaml:"prefix"`
		Ellipsis string `yaml:"ellipsis"`
	} `yaml:"codes"`
	Findings map[string]FindingConfig `yaml:"findings"`
}

// Pattern is a regular expression template with a numeric threshold. {min}
// in Pattern is replaced by Min before compiling.
type Pattern struct {
	Pattern string `yaml:"pattern"`
	Min     int    `yaml:"min"`
}

// FindingConfig is the severity and the detail text of one finding kind.
type FindingConfig struct {
	Severity string `yaml:"severity"`
	Detail   string `yaml:"detail"`
}
