package spec

// Limits is the content of limits.yml.
type Limits struct {
	MaxInput          int         `yaml:"max_input"`
	ChunkSize         int         `yaml:"chunk_size"`
	ChunkOverlap      int         `yaml:"chunk_overlap"`
	MaxMatchesPerRule int         `yaml:"max_matches_per_rule"`
	MaxPasses         int         `yaml:"max_passes"`
	SeedWindow        int         `yaml:"seed_window"`
	Placeholder       Placeholder `yaml:"placeholder"`
	Priorities        Priorities  `yaml:"priorities"`
	SystemRules       SystemRules `yaml:"system_rules"`
	Unavailable       Verdict     `yaml:"unavailable"`
	Repeat            Repeat      `yaml:"repeat"`
	Scanners          Scanners    `yaml:"scanners"`
	Decode            Decode      `yaml:"decode"`
	// LiteralRules are the ids of the regex rules that Literals runs: formats
	// with a fixed provider prefix, which do not need a nearby word to be sure.
	LiteralRules []string `yaml:"literal_rules"`
}

// Placeholder frames the rule id in a replacement.
type Placeholder struct {
	Prefix string `yaml:"prefix"`
	Suffix string `yaml:"suffix"`
}

// Priorities are the merge precedences, higher wins.
type Priorities struct {
	Generic  int `yaml:"generic"`
	Context  int `yaml:"context"`
	Specific int `yaml:"specific"`
}

// SystemRules are the ids of findings that no regex rule produces.
type SystemRules struct {
	Oversize             string `yaml:"oversize"`
	ScanLimit            string `yaml:"scan_limit"`
	PrivateKey           string `yaml:"private_key"`
	EnvSecret            string `yaml:"env_secret"`
	EnvDumpValue         string `yaml:"env_dump_value"`
	KubernetesSecretData string `yaml:"kubernetes_secret_data"`
	TerraformSensitive   string `yaml:"terraform_sensitive"`
}

// Repeat bounds the search for further occurrences of a found secret.
type Repeat struct {
	MinLen       int      `yaml:"min_len"`
	MaxLen       int      `yaml:"max_len"`
	MaxSecrets   int      `yaml:"max_secrets"`
	MaxPerSecret int      `yaml:"max_per_secret"`
	MaxScan      int      `yaml:"max_scan"`
	Skip         []string `yaml:"skip"`
}

// Verdict is a rule, category and reason shown to the user.
type Verdict struct {
	Rule     string `yaml:"rule"`
	Category string `yaml:"category"`
	Why      string `yaml:"why"`
}

// Decode sets how findings in decoded text are reported. The decoders and
// their bounds live in internal/decode.
type Decode struct {
	// MinPriority is the weakest kind of rule whose match in decoded text
	// counts: "generic", "context" or "specific". The entropy rule is generic,
	// so keeping it out stops decoded noise from being reported.
	MinPriority string `yaml:"min_priority"`
	// RegexOnly names the decoders whose variants skip the structural scanners.
	RegexOnly []string `yaml:"regex_only"`
}

// Priority resolves MinPriority against the merge precedences.
func (d Decode) Priority(p Priorities) (int, bool) {
	switch d.MinPriority {
	case "generic":
		return p.Generic, true
	case "context":
		return p.Context, true
	case "specific":
		return p.Specific, true
	}
	return 0, false
}
