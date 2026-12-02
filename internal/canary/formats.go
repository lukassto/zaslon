package canary

// Formats describes the decoy values and the files built from them. It comes
// from the embedded assets/formats.yaml.
type Formats struct {
	Version   int                  `yaml:"version"`
	Alphabets map[string]string    `yaml:"alphabets"`
	Values    map[string]ValueSpec `yaml:"values"`
	Kinds     map[string]KindSpec  `yaml:"kinds"`
}

// ValueSpec is one secret-shaped value: Prefix, then Length random characters
// of Alphabet, then an optional wrong checksum.
type ValueSpec struct {
	Prefix   string      `yaml:"prefix"`
	Alphabet string      `yaml:"alphabet"`
	Length   int         `yaml:"length"`
	Wrap     int         `yaml:"wrap"`
	Poison   *PoisonSpec `yaml:"poison"`
	Check    *CheckSpec  `yaml:"check"`
}

// PoisonSpec replaces one random character by one the real format never uses
// at that position. Alphabet is what is written, Real what the real provider
// format allows there. The two must not overlap.
type PoisonSpec struct {
	At       int    `yaml:"at"`
	Alphabet string `yaml:"alphabet"`
	Real     string `yaml:"real"`
}

// CheckSpec appends a checksum of the random part that is wrong on purpose.
type CheckSpec struct {
	Algo     string `yaml:"algo"`
	Alphabet string `yaml:"alphabet"`
	Length   int    `yaml:"length"`
}

// KindSpec is a file template. Placeholders are written {value_id}.
type KindSpec struct {
	FileName string `yaml:"file_name"`
	Template string `yaml:"template"`
}

// DefaultFormats returns the embedded formats, validated against cfg.
func DefaultFormats(cfg Config) (Formats, error) { return ParseFormats(formatsYAML, cfg) }

// ParseFormats decodes and validates formats. Unknown fields are errors.
func ParseFormats(data []byte, cfg Config) (Formats, error) {
	var f Formats
	if err := decodeStrict(data, &f); err != nil {
		return Formats{}, newErr(IDFormatsInvalid, err, "yaml")
	}
	if err := f.validate(cfg); err != nil {
		return Formats{}, newErr(IDFormatsInvalid, nil, err.Error())
	}
	return f, nil
}

// KindNames returns the kinds in sorted order.
func (f Formats) KindNames() []string { return sortedKeys(f.Kinds) }
