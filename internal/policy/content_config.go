package policy

import (
	"errors"
	"fmt"
)

// ContentCfg is the data of the content analysers, see content.go.
type ContentCfg struct {
	// MaxBytes is the size over which new text is not analysed and asks.
	MaxBytes int `yaml:"max_bytes"`
	// MaxFindings bounds the findings one analyser reports for one text.
	MaxFindings int `yaml:"max_findings"`
	// Fields names the input fields of the file tools that carry text.
	Fields ContentFields `yaml:"fields"`
	// Formats say which analyser reads which files.
	Formats []ContentFormat `yaml:"formats"`
	// Lifecycle and Registry are the data of the two analysers.
	Lifecycle LifecycleCfg `yaml:"lifecycle"`
	Registry  RegistryCfg  `yaml:"registry"`
	// BuildScript, Workflow and Scanner are the data of the other analysers.
	BuildScript BuildScriptCfg `yaml:"build_script"`
	Workflow    WorkflowCfg    `yaml:"workflow"`
	Scanner     ScannerCfg     `yaml:"scanner"`
	// ScannerWeakening, Dependency, Compose and Makefile are the data of the
	// analysers that read the settings of tools, see content_config_flow.go.
	ScannerWeakening ScannerWeakeningCfg `yaml:"scanner_weakening"`
	Dependency       DependencyCfg       `yaml:"dependency"`
	Compose          ComposeCfg          `yaml:"compose"`
	Makefile         MakefileCfg         `yaml:"makefile"`
	// Details are the sentences for the {detail} of a rule text, by finding class.
	Details map[string]string `yaml:"details"`
}

// ContentFields are the fields of a file tool's input. A call with Whole
// replaces the file, one with New (and Old) changes a fragment, and Edits
// holds a list of such fragments.
type ContentFields struct {
	Whole string `yaml:"whole"`
	New   string `yaml:"new"`
	Old   string `yaml:"old"`
	Edits string `yaml:"edits"`
}

// ContentFormat names the analyser of a set of files, which are matched by
// base name with the usual wildcards and without case.
type ContentFormat struct {
	Analyzer string   `yaml:"analyzer"`
	Files    []string `yaml:"files"`
}

// LifecycleCfg is the data of the npm lifecycle script analyser.
type LifecycleCfg struct {
	// Scripts are the names, as patterns, of the scripts that run on install or publish.
	Scripts []string `yaml:"scripts"`
}

// RegistryCfg is the data of the registry file analyser.
type RegistryCfg struct {
	// Keys are the settings whose value names a registry or an index.
	Keys []string `yaml:"keys"`
	// AcceptedHosts and AcceptedURLs are lists (@name) of the registries that
	// need no ask: hosts, which also cover their subdomains, and URL patterns.
	AcceptedHosts []string `yaml:"accepted_hosts"`
	AcceptedURLs  []string `yaml:"accepted_urls"`
	// LoopbackHosts are hosts of the own machine: a registry there is not
	// known, but a scheme without encryption is no worse than on a loopback.
	LoopbackHosts   []string `yaml:"loopback_hosts"`
	InsecureSchemes []string `yaml:"insecure_schemes"`
	// TLSOff are patterns for a line that turns off the certificate check of
	// a package manager.
	TLSOff []string `yaml:"tls_off"`
}

func (c *ContentCfg) validate() error {
	if c.MaxBytes <= 0 || c.MaxFindings <= 0 {
		return errors.New("policy: content limits must be positive")
	}
	f := c.Fields
	if f.Whole == "" || f.New == "" || f.Old == "" || f.Edits == "" {
		return errors.New("policy: content fields need whole, new, old and edits")
	}
	if err := c.validateFormats(); err != nil {
		return err
	}
	for _, class := range contentClasses() {
		if c.Details[class] == "" {
			return fmt.Errorf("policy: content details miss the class %s", class)
		}
	}
	return nil
}

func (c *ContentCfg) validateFormats() error {
	known := contentFactories()
	for _, fm := range c.Formats {
		if _, ok := known[fm.Analyzer]; !ok || len(fm.Files) == 0 {
			return fmt.Errorf("policy: content format %q is unknown or has no files", fm.Analyzer)
		}
	}
	return nil
}
