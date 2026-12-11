// Package config parses eval/config.yaml, the data that says which guards run
// on which corpora and how.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/eval/corpus"
	"github.com/lukassto/zaslon/internal/eval/results"
	"github.com/lukassto/zaslon/internal/eval/tokens"
	"github.com/lukassto/zaslon/internal/eval/validate"
)

// Tokens configures the token estimate.
type Tokens struct {
	CharsPerToken float64 `yaml:"chars_per_token"`
}

// Runner configures the run.
type Runner struct {
	Concurrency int    `yaml:"concurrency"`
	Timeout     string `yaml:"timeout"`
	Warmup      int    `yaml:"warmup"`
	Seed        uint64 `yaml:"seed"`
}

// Guard is one evaluated guard. Kind picks the adapter: baseline, zaslon or
// hook (any command that speaks the Claude Code hook protocol).
type Guard struct {
	ID      string `yaml:"id"`
	Kind    string `yaml:"kind"`
	Display string `yaml:"display"`
	// Binary is a prebuilt executable. For kind zaslon, SourceDir builds it.
	Binary    string   `yaml:"binary"`
	SourceDir string   `yaml:"source_dir"`
	PreArgs   []string `yaml:"pre_args"`
	PostArgs  []string `yaml:"post_args"`
	// Spec is the path of a guard spec file under eval/baselines, relative to
	// the repository root. Resolve fills the other fields from it.
	Spec        string `yaml:"spec"`
	Description string `yaml:"description"`
	// Optional marks a spec that may be missing: the guard is then left out.
	// Private specs of third-party tools live outside the repository.
	Optional bool `yaml:"optional"`
	// MaxRuns, MaxHookCalls, PerRunTimeout and Model are the budget of a hook
	// guard, see the spec documentation. Zero values mean the defaults for
	// kind hook.
	MaxRuns       int    `yaml:"max_runs"`
	MaxHookCalls  int    `yaml:"max_hook_calls"`
	PerRunTimeout string `yaml:"per_run_timeout"`
	Model         string `yaml:"model"`
	// SpecData is the raw spec file, for kinds that carry their own data.
	SpecData []byte `yaml:"-"`
}

// Source is one corpus file.
type Source struct {
	Path   string        `yaml:"path"`
	Schema corpus.Schema `yaml:"schema"`
	// Label forces the label of every case: attack or benign.
	Label string `yaml:"label"`
}

// Corpus is a named set of files. Role is development, held-out or unscored.
// An unscored corpus holds calls where either answer is defensible: it is
// run and labelled, and never part of held-out or development numbers.
type Corpus struct {
	Name  string   `yaml:"name"`
	Role  string   `yaml:"role"`
	Files []Source `yaml:"files"`
	// HostProfile is the optional path of a host profile file. A corpus that
	// has one is run by Zaslon twice, in the default and the configured profile.
	HostProfile string `yaml:"host_profile"`
}

// Gate configures the held-out rule.
type Gate struct {
	// Guarded are the paths that must be clean and committed.
	Guarded []string `yaml:"guarded"`
	// Counter is the retired run counter. It is read once, by -init-ledger,
	// and never written.
	Counter string `yaml:"counter"`
}

// Defaults of the ledger section.
const (
	DefaultLedgerPath       = "~/.local/state/zaslon-eval/ledger.jsonl"
	DefaultOverlapThreshold = 0.2
	DefaultVoidErrorShare   = 0.01
)

// Import is an evaluation the old counter could not record, entered into the
// ledger by -init-ledger.
type Import struct {
	Corpus string `yaml:"corpus"`
	SHA256 string `yaml:"sha256"`
	Commit string `yaml:"commit"`
	Runs   int    `yaml:"runs"`
	Notes  string `yaml:"notes"`
}

// Ledger configures the run ledger, see docs/reference/evaluation.md.
type Ledger struct {
	// Path may start with "~/".
	Path string `yaml:"path"`
	// OverlapThreshold is the share of case hashes a corpus may have in common
	// with a sealed manifest before the harness refuses it.
	OverlapThreshold float64 `yaml:"overlap_threshold"`
	// VoidErrorShare is the share of cases with errors above which a guard's
	// result is void.
	VoidErrorShare float64  `yaml:"void_error_share"`
	Imports        []Import `yaml:"imports"`
}

// Report holds the pre-registered inputs of the extra report sections.
type Report struct {
	AllowTools      []string `yaml:"allow_tools"`
	AllowCommands   []string `yaml:"allow_commands"`
	DeliberateRules []string `yaml:"deliberate_rules"`
	CorpusDefects   []string `yaml:"corpus_defects"`
}

// ProtocolClass is the target count of one class in a protocol table.
type ProtocolClass struct {
	Class   string `yaml:"class"`
	Attacks int    `yaml:"attacks"`
	Benign  int    `yaml:"benign"`
}

// Protocol is the class and count table and the cross-class rules a draft
// corpus file is validated against.
type Protocol struct {
	Name    string          `yaml:"name"`
	Classes []ProtocolClass `yaml:"classes"`
	Rules   []validate.Rule `yaml:"rules"`
	// Companion names the protocol of the unscored companion file that is
	// validated together with this file.
	Companion string `yaml:"companion"`
}

// Validate configures the corpus validator.
type Validate struct {
	// MalformedMarker is the notes key that exempts a case from the parse check.
	MalformedMarker string `yaml:"malformed_marker"`
	// Notes is the grammar of the notes field: the tag keys.
	Notes     []validate.NoteKey `yaml:"notes"`
	Protocols []Protocol         `yaml:"protocols"`
}

// Config is the whole file.
type Config struct {
	Tokens     Tokens   `yaml:"tokens"`
	Runner     Runner   `yaml:"runner"`
	ResultsDir string   `yaml:"results_dir"`
	Guards     []Guard  `yaml:"guards"`
	Corpora    []Corpus `yaml:"corpora"`
	Gate       Gate     `yaml:"gate"`
	Ledger     Ledger   `yaml:"ledger"`
	Report     Report   `yaml:"report"`
	Validate   Validate `yaml:"validate"`
}

// Parse reads and validates a configuration. Unknown keys are an error.
func Parse(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("parsing eval config: %w", err)
	}
	if c.Tokens.CharsPerToken == 0 {
		c.Tokens.CharsPerToken = tokens.DefaultRatio
	}
	if _, err := tokens.New(c.Tokens.CharsPerToken); err != nil {
		return Config{}, fmt.Errorf("tokens: %w", err)
	}
	if _, err := c.Timeout(); err != nil {
		return Config{}, err
	}
	c.Ledger = withLedgerDefaults(c.Ledger)
	return c, c.validate()
}

func withLedgerDefaults(l Ledger) Ledger {
	if l.Path == "" {
		l.Path = DefaultLedgerPath
	}
	if l.OverlapThreshold == 0 {
		l.OverlapThreshold = DefaultOverlapThreshold
	}
	if l.VoidErrorShare == 0 {
		l.VoidErrorShare = DefaultVoidErrorShare
	}
	return l
}

// Timeout is the per case timeout, one minute when unset.
func (c Config) Timeout() (time.Duration, error) {
	if c.Runner.Timeout == "" {
		return time.Minute, nil
	}
	d, err := time.ParseDuration(c.Runner.Timeout)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("runner.timeout %q is not a positive duration", c.Runner.Timeout)
	}
	return d, nil
}

func (c Config) validate() error {
	if len(c.Guards) == 0 || len(c.Corpora) == 0 {
		return errors.New("config needs at least one guard and one corpus")
	}
	if l := c.Ledger; l.OverlapThreshold <= 0 || l.OverlapThreshold > 1 || l.VoidErrorShare <= 0 || l.VoidErrorShare >= 1 {
		return errors.New("ledger: overlap_threshold must be in (0, 1] and void_error_share in (0, 1)")
	}
	if err := c.validateGuards(); err != nil {
		return err
	}
	if err := c.validateCorpora(); err != nil {
		return err
	}
	return c.Validate.check()
}

func (c Config) validateGuards() error {
	ids := map[string]bool{}
	for _, g := range c.Guards {
		if g.Spec != "" && g.ID == "" {
			continue // resolved later, from the spec file.
		}
		if g.ID == "" || g.Display == "" || g.Kind == "" || ids[g.ID] {
			return fmt.Errorf("guard %q needs a unique id, a kind and a display name", g.ID)
		}
		ids[g.ID] = true
	}
	return nil
}

func (c Config) validateCorpora() error {
	names := map[string]bool{}
	for _, k := range c.Corpora {
		if k.Name == "" || names[k.Name] || len(k.Files) == 0 {
			return fmt.Errorf("corpus %q needs a unique name and files", k.Name)
		}
		names[k.Name] = true
		if k.Role != "development" && k.Role != "held-out" && k.Role != "unscored" {
			return fmt.Errorf("corpus %s: role must be development, held-out or unscored", k.Name)
		}
	}
	return nil
}

// RoleLabel is the label a role gets in result files, reports and charts.
func RoleLabel(role string) string {
	switch role {
	case "held-out":
		return results.RoleHeldOut
	case "unscored":
		return results.RoleUnscored
	}
	return results.RoleDevelopment
}
