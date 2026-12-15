package mcp

import (
	"bytes"
	_ "embed" // the catalog is part of the binary, so a missing file can never mean "no checks".
	"errors"
	"fmt"
	"io"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/catalog.yml
var catalogYAML []byte

//go:embed data/defaults.yml
var defaultsYAML []byte

// SourceDefaults decodes the embedded default settings. The generator reads
// its input through it and a test proves the generated defaults equal it.
func SourceDefaults() (Settings, error) {
	var s Settings
	if err := decodeStrict(defaultsYAML, &s); err != nil {
		return Settings{}, fmt.Errorf("mcp defaults: %w", err)
	}
	return s, nil
}

// builtinDefaults returns the compiled default settings, fresh on every call.
func builtinDefaults() (Settings, error) {
	if s := generatedDefaults(); s != nil {
		return *s, nil
	}
	return SourceDefaults()
}

// boolPtr is used by the generated defaults for optional switches.
func boolPtr(b bool) *bool { return &b }

// Catalog is the embedded data that no layer changes.
type Catalog struct {
	Classes map[string][]string `yaml:"classes"`
	Floors  map[string]Verdict  `yaml:"floors"`
	Scan    ScanData            `yaml:"scan"`
	Install InstallData         `yaml:"install"`
	Limits  Limits              `yaml:"limits"`
	Trust   TrustData           `yaml:"trust"`
	// Fields is the table of input field names, loaded from fields.yml.
	Fields FieldsData `yaml:"-"`

	words map[string]Class
}

// TrustData is data of the trust checks that no layer changes.
type TrustData struct {
	// WarnBefore is how long before a record runs out doctor starts to warn.
	WarnBefore time.Duration `yaml:"warn_before"`
}

// ScanData names the tools whose input is searched for secrets.
type ScanData struct {
	Tools    []string `yaml:"tools"`
	Prefixes []string `yaml:"prefixes"`
}

// InstallData is the data of the install and config checks.
type InstallData struct {
	CLI             CLIData  `yaml:"cli"`
	Launchers       []string `yaml:"launchers"`
	TempDirs        []string `yaml:"temp_dirs"`
	TempVars        []string `yaml:"temp_vars"`
	RegistryHosts   []string `yaml:"registry_hosts"`
	LoopbackHosts   []string `yaml:"loopback_hosts"`
	InsecureSchemes []string `yaml:"insecure_schemes"`
	ConfigFiles     []string `yaml:"config_files"`
	SettingsFiles   []string `yaml:"settings_files"`
	SettingsMarkers []string `yaml:"settings_markers"`
	Writers         []string `yaml:"writers"`
	TextFields      []string `yaml:"text_fields"`
	EditListField   string   `yaml:"edit_list_field"`
}

// CLIData describes `claude mcp add`.
type CLIData struct {
	Command    string   `yaml:"command"`
	Subcommand string   `yaml:"subcommand"`
	Add        []string `yaml:"add"`
}

// Limits bound what the package reads and stores.
type Limits struct {
	MaxFileBytes    int `yaml:"max_file_bytes"`
	MaxRules        int `yaml:"max_rules"`
	MaxServers      int `yaml:"max_servers"`
	MaxPinFileBytes int `yaml:"max_pin_file_bytes"`
	MaxPinServers   int `yaml:"max_pin_servers"`
	MaxPinTools     int `yaml:"max_pin_tools"`
	MaxKeys         int `yaml:"max_keys"`
	// MaxTrustFileBytes and MaxTrustRecords bound the trust file.
	MaxTrustFileBytes int `yaml:"max_trust_file_bytes"`
	MaxTrustRecords   int `yaml:"max_trust_records"`
}

// SourceCatalog decodes the embedded YAML files. The generator reads its input
// through it and a test proves the generated catalog equal it. The result is
// not validated, so it holds no derived index.
func SourceCatalog() (*Catalog, error) {
	var c Catalog
	if err := decodeStrict(catalogYAML, &c); err != nil {
		return nil, fmt.Errorf("mcp catalog: %w", err)
	}
	if err := decodeStrict(fieldsYAML, &c.Fields); err != nil {
		return nil, fmt.Errorf("mcp fields: %w", err)
	}
	return &c, nil
}

// DefaultCatalog returns the embedded catalog. The hook runs on the Go table
// generated from the YAML, so it parses no YAML; only the bootstrap build of
// the generator reads the sources. Every call builds fresh values.
func DefaultCatalog() (*Catalog, error) {
	c := generatedCatalog()
	if c == nil {
		var err error
		if c, err = SourceCatalog(); err != nil {
			return nil, err
		}
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("mcp catalog: %w", err)
	}
	if err := c.Fields.validate(); err != nil {
		return nil, fmt.Errorf("mcp fields: %w", err)
	}
	return c, nil
}

func (c *Catalog) validate() error {
	if err := c.indexWords(); err != nil {
		return err
	}
	for _, cl := range []Class{ClassRead, ClassWrite, ClassDanger, ClassUnknown} {
		if !c.Floors[string(cl)].valid() {
			return fmt.Errorf("floor of class %s is not allow, ask or deny", cl)
		}
	}
	l := c.Limits
	for _, v := range []int{l.MaxFileBytes, l.MaxRules, l.MaxServers, l.MaxPinFileBytes, l.MaxPinServers, l.MaxPinTools, l.MaxKeys, l.MaxTrustFileBytes, l.MaxTrustRecords} {
		if v <= 0 {
			return errors.New("every limit must be positive")
		}
	}
	if c.Trust.WarnBefore <= 0 {
		return errors.New("trust.warn_before must be positive")
	}
	if len(c.Install.TempDirs) == 0 || len(c.Install.Launchers) == 0 || c.Install.CLI.Command == "" {
		return errors.New("install data is incomplete")
	}
	return nil
}

// indexWords builds the word table and rejects a word of two classes.
func (c *Catalog) indexWords() error {
	c.words = map[string]Class{}
	for _, cl := range []Class{ClassRead, ClassWrite, ClassDanger} {
		if len(c.Classes[string(cl)]) == 0 {
			return fmt.Errorf("class %s has no words", cl)
		}
		for _, w := range c.Classes[string(cl)] {
			if _, dup := c.words[w]; dup {
				return fmt.Errorf("word %q is in two classes", w)
			}
			c.words[w] = cl
		}
	}
	return nil
}

func decodeStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode yaml: %w", err)
	}
	return nil
}

// Scans reports whether the input of the tool is searched for secrets.
func (c *Catalog) Scans(tool string) bool {
	if contains(c.Scan.Tools, tool) {
		return true
	}
	for _, p := range c.Scan.Prefixes {
		if p != "" && len(tool) > len(p) && tool[:len(p)] == p {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
