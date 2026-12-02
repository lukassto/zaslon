package canary

// Config holds every tunable of the package. DefaultConfig reads it from the
// embedded assets/config.yaml.
type Config struct {
	Version int         `yaml:"version"`
	Limits  Limits      `yaml:"limits"`
	Match   MatchConfig `yaml:"match"`
	Hash    HashConfig  `yaml:"hash"`
	ID      IDConfig    `yaml:"id"`
	State   StateConfig `yaml:"state"`
	Plant   PlantConfig `yaml:"plant"`
	Paths   PathConfig  `yaml:"paths"`
}

// Limits bound memory and time. Every loop over outside data is bounded by one.
type Limits struct {
	MaxCanaries        int   `yaml:"max_canaries"`
	MaxFileBytes       int64 `yaml:"max_file_bytes"`
	MaxRecordBytes     int64 `yaml:"max_record_bytes"`
	MaxScanBytes       int   `yaml:"max_scan_bytes"`
	MaxHits            int   `yaml:"max_hits"`
	MaxAnchorsPerValue int   `yaml:"max_anchors_per_value"`
	MaxValuesPerKind   int   `yaml:"max_values_per_kind"`
}

// MatchConfig controls which encodings are searched and how strong an anchor is.
type MatchConfig struct {
	// Forms names the encodings of an anchor that are searched: plain, base64, base64url, hex.
	Forms []string `yaml:"forms"`
	// Views names the transformed copies of the text that are searched in
	// addition to the text itself: split (whitespace and quotes removed) and
	// percent (percent escapes decoded).
	Views []string `yaml:"views"`
	// StripChars are removed from the text for the second, split-tolerant pass.
	StripChars string `yaml:"strip_chars"`
	// MinAnchorBits is the entropy an anchor must carry, so a chance hit is negligible.
	MinAnchorBits int `yaml:"min_anchor_bits"`
	// MinNeedleLength drops encoded needles too short to be distinctive.
	MinNeedleLength int `yaml:"min_needle_length"`
}

// HashConfig shapes the short reference that stands in for a value in logs.
type HashConfig struct {
	Prefix string `yaml:"prefix"`
	Length int    `yaml:"length"`
}

// IDConfig shapes canary ids, which are also record file names.
type IDConfig struct {
	Prefix   string `yaml:"prefix"`
	Alphabet string `yaml:"alphabet"`
	Length   int    `yaml:"length"`
}

// StateConfig names the files inside the state directory.
type StateConfig struct {
	RecordSuffix string `yaml:"record_suffix"`
	LockName     string `yaml:"lock_name"`
}

// PlantConfig controls planting.
type PlantConfig struct {
	GitIgnore  bool   `yaml:"git_ignore"`
	IgnoreFile string `yaml:"ignore_file"`
	FileMode   Mode   `yaml:"file_mode"`
	DirMode    Mode   `yaml:"dir_mode"`
	// IgnoreMode is the mode of the ignore file, which is not secret.
	IgnoreMode Mode `yaml:"ignore_mode"`
}

// PathConfig controls how decoy paths are compared.
type PathConfig struct {
	// FoldCase compares paths without regard to case, because the default
	// file systems of macOS and Windows do.
	FoldCase bool `yaml:"fold_case"`
}

// DefaultConfig returns the embedded configuration, validated.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes and validates a configuration. Unknown fields are errors.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	if err := decodeStrict(data, &c); err != nil {
		return Config{}, newErr(IDConfigInvalid, err, "yaml")
	}
	if err := c.validate(); err != nil {
		return Config{}, newErr(IDConfigInvalid, nil, err.Error())
	}
	return c, nil
}
