package provenance

import (
	"bytes"
	_ "embed" // provenance.yaml is part of the binary.
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"

	"go.yaml.in/yaml/v3"
)

//go:embed data/provenance.yaml
var configYAML []byte

// Config is the typed form of data/provenance.yaml.
type Config struct {
	Limits struct {
		MaxText        int   `yaml:"max_text_bytes"`
		MaxInput       int   `yaml:"max_input_bytes"`
		MaxValues      int   `yaml:"max_values"`
		MaxEntries     int   `yaml:"max_entries"`
		MaxUser        int   `yaml:"max_user"`
		MaxTokens      int   `yaml:"max_user_tokens"`
		MaxFile        int64 `yaml:"max_file_bytes"`
		MaxValue       int   `yaml:"max_value_bytes"`
		MaxProjectFile int64 `yaml:"max_project_file_bytes"`
		MaxTool        int   `yaml:"max_tool"`
		FingerprintLen int   `yaml:"fingerprint_bytes"`
		KeyLen         int   `yaml:"key_bytes"`
	} `yaml:"limits"`
	Thresholds struct {
		Host    int `yaml:"min_host"`
		URL     int `yaml:"min_url"`
		Package int `yaml:"min_package"`
		Command int `yaml:"min_command"`
		Email   int `yaml:"min_email"`
	} `yaml:"thresholds"`
	// Tokens controls how the words of the user's prompt are kept.
	Tokens struct {
		// Separators are the characters that cut a text into words, besides white space.
		Separators string `yaml:"separators"`
		// Min is the length below which a word is not kept.
		Min int `yaml:"min"`
		// CommandMin is the length from which a word of a command must have
		// been typed by the user for the command to count as typed.
		CommandMin int `yaml:"command_min"`
		// GenericWords are program and subcommand names that a command needs
		// whatever it is about, so the user does not have to have typed them.
		GenericWords []string `yaml:"generic_words"`
	} `yaml:"tokens"`
	Files struct {
		Suffix    string      `yaml:"suffix"`
		LockName  string      `yaml:"lock_name"`
		TmpPrefix string      `yaml:"tmp_prefix"`
		Mode      fs.FileMode `yaml:"file_mode"`
	} `yaml:"files"`
	WellKnownHosts []string `yaml:"well_known_hosts"`
	ProjectFiles   []string `yaml:"project_files"`
	FileExtensions []string `yaml:"file_extensions"`
	Patterns       struct {
		URL            string `yaml:"url"`
		Email          string `yaml:"email"`
		HostLike       string `yaml:"hostlike"`
		IPv4           string `yaml:"ipv4"`
		NetworkCommand string `yaml:"network_command"`
		Install        string `yaml:"install"`
		PackageName    string `yaml:"package_name"`
		CommandStart   string `yaml:"command_start"`
		StartupPath    string `yaml:"startup_path"`
		PathToken      string `yaml:"path_token"`
		ExecContext    string `yaml:"exec_context"`
		// HeredocStart finds the delimiter of a heredoc on a command line.
		HeredocStart string `yaml:"heredoc_start"`
		// HeredocConsumer finds a command on that line that runs its input.
		HeredocConsumer string `yaml:"heredoc_consumer"`
		// CodeCall finds code in a heredoc body that talks to the network or
		// starts a process.
		CodeCall string `yaml:"code_call"`
	} `yaml:"patterns"`
	// Research is the stance for a session that searches the web and then
	// fetches what the search returned.
	Research struct {
		// Tools are the calls the stance applies to.
		Tools []string `yaml:"tools"`
		// Sources are the tools whose output may name a URL to fetch. Pages
		// are not among them: a link inside a page is content.
		Sources []string `yaml:"sources"`
		// PerOrigin is how many fetches of one origin pass before the normal
		// check applies again.
		PerOrigin int `yaml:"per_origin"`
	} `yaml:"research"`
	CheckedTools struct {
		Shell    []string `yaml:"shell"`
		Names    []string `yaml:"names"`
		Prefixes []string `yaml:"prefixes"`
	} `yaml:"checked_tools"`
	Separators    []string `yaml:"segment_separators"`
	SkipFields    []string `yaml:"skip_fields"`
	EscalateAllow []Kind   `yaml:"escalate_allow"`
}

// DefaultConfig returns the embedded, validated configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes YAML with unknown keys rejected and validates it.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("provenance config: %w", err)
	}
	return c, c.validate()
}

func (c Config) validate() error {
	l := c.Limits
	for name, v := range map[string]int{
		"max_text_bytes": l.MaxText, "max_input_bytes": l.MaxInput, "max_values": l.MaxValues,
		"max_entries": l.MaxEntries, "max_user": l.MaxUser, "max_user_tokens": l.MaxTokens,
		"token_min": c.Tokens.Min, "token_command_min": c.Tokens.CommandMin, "max_value_bytes": l.MaxValue,
		"max_tool": l.MaxTool, "fingerprint_bytes": l.FingerprintLen, "key_bytes": l.KeyLen,
	} {
		if v <= 0 {
			return fmt.Errorf("provenance config: limits.%s must be positive", name)
		}
	}
	if l.MaxFile <= 0 || l.MaxProjectFile <= 0 || l.FingerprintLen > 32 {
		return errors.New("provenance config: file limits must be positive and fingerprint_bytes at most 32")
	}
	if c.Files.Suffix == "" || c.Files.LockName == "" || c.Files.TmpPrefix == "" || c.Files.Mode == 0 {
		return errors.New("provenance config: files.* must be set")
	}
	if c.Research.PerOrigin < 1 || len(c.Research.Tools) == 0 || len(c.Research.Sources) == 0 {
		return errors.New("provenance config: research.per_origin must be positive and tools and sources set")
	}
	_, err := compile(c)
	return err
}

// patterns are the compiled expressions of a [Config].
type patterns struct {
	url, email, hostLike, ipv4, netCmd, install, pkg, cmdStart, startup, pathTok, execCtx, hdStart, hdConsumer, codeCall *regexp.Regexp
}

func compile(c Config) (*patterns, error) {
	p := c.Patterns
	var out patterns
	for _, e := range []struct {
		src string
		dst **regexp.Regexp
	}{
		{p.URL, &out.url},
		{p.Email, &out.email},
		{p.HostLike, &out.hostLike},
		{p.IPv4, &out.ipv4},
		{p.NetworkCommand, &out.netCmd},
		{p.Install, &out.install},
		{p.PackageName, &out.pkg},
		{p.CommandStart, &out.cmdStart},
		{p.StartupPath, &out.startup},
		{p.PathToken, &out.pathTok},
		{p.ExecContext, &out.execCtx},
		{p.HeredocStart, &out.hdStart},
		{p.HeredocConsumer, &out.hdConsumer},
		{p.CodeCall, &out.codeCall},
	} {
		re, err := regexp.Compile(e.src)
		if err != nil {
			return nil, fmt.Errorf("provenance config: bad pattern %q: %w", e.src, err)
		}
		if e.src == "" {
			return nil, errors.New("provenance config: empty pattern")
		}
		*e.dst = re
	}
	return &out, nil
}
