package spec

// Scanners groups the parameters of the structural scanners.
type Scanners struct {
	PEM        PEM        `yaml:"pem"`
	Env        Env        `yaml:"env"`
	Kubernetes Kubernetes `yaml:"kubernetes"`
	Docker     Docker     `yaml:"docker"`
	Terraform  Terraform  `yaml:"terraform"`
	JSON       JSON       `yaml:"json"`
}

// PEM configures the private key block scanner.
type PEM struct {
	Guard         string   `yaml:"guard"`
	Begin         string   `yaml:"begin"`
	End           string   `yaml:"end"`
	Dashes        string   `yaml:"dashes"`
	MinBody       int      `yaml:"min_body"`
	LabelScan     int      `yaml:"label_scan"`
	LabelSuffixes []string `yaml:"label_suffixes"`
	HeaderNameMax int      `yaml:"header_name_max"`
}

// Env configures the environment dump scanner.
type Env struct {
	Guard    string   `yaml:"guard"`
	BlockMin int      `yaml:"block_min"`
	Prefixes []string `yaml:"prefixes"`
	Dump     EnvDump  `yaml:"dump"`
}

// EnvDump bounds the values redacted by shape inside an environment dump.
type EnvDump struct {
	MinLen     int     `yaml:"min_len"`
	MaxLen     int     `yaml:"max_len"`
	MinEntropy float64 `yaml:"min_entropy"`
}

// Kubernetes configures the Secret manifest scanner.
type Kubernetes struct {
	Guard              string `yaml:"guard"`
	KindPattern        string `yaml:"kind_pattern"`
	YAMLMapKeyPattern  string `yaml:"yaml_map_key_pattern"`
	YAMLEntryPattern   string `yaml:"yaml_entry_pattern"`
	JSONDataKeyPattern string `yaml:"json_data_key_pattern"`
	DocumentSeparator  string `yaml:"document_separator"`
	MaxMatches         int    `yaml:"max_matches"`
}

// Docker configures the container environment scanner.
type Docker struct {
	Guard string `yaml:"guard"`
	Key   string `yaml:"key"`
}

// Terraform configures the sensitive value scanner.
type Terraform struct {
	Guard              string `yaml:"guard"`
	SensitivePattern   string `yaml:"sensitive_pattern"`
	ValueKey           string `yaml:"value_key"`
	SensitiveValuesKey string `yaml:"sensitive_values_key"`
	ValueWindow        int    `yaml:"value_window"`
	MaxKeys            int    `yaml:"max_keys"`
	MaxMatches         int    `yaml:"max_matches"`
}

// JSON bounds the JSON value reader shared by the scanners.
type JSON struct {
	MaxValue int `yaml:"max_value"`
}
