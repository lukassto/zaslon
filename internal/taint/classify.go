package taint

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/slashpath"
)

// Source kinds produced by the default configuration. Callers may add their
// own, for example "issue" or "tool-output", when the policy engine knows more
// than a tool name. A test keeps these equal to data/taint.yaml.
const (
	KindWeb  = "web"
	KindMCP  = "mcp"
	KindFile = "file"
	// KindBashNetwork is the output of a shell command that fetched from the network.
	KindBashNetwork = "bash-network"
)

// Values of BashRule.Ref.
const (
	refHost    = "host"
	refCommand = "command"
)

func itoa(i int) string { return strconv.Itoa(i) }

// Classifier decides which tools and reads bring in content the user did not
// write. Its rules come from [Config].
type Classifier struct {
	tools []toolRule
	read  Source
	bash  bashClassifier
}

type toolRule struct {
	src    Source
	names  []string
	prefix string
}

// NewClassifier builds a Classifier from the validated rules of cfg.
func NewClassifier(cfg Config) (*Classifier, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	c := &Classifier{}
	for _, r := range cfg.Classify.Tools {
		tier, _ := ParseTier(r.Tier)
		c.tools = append(c.tools, toolRule{Source{Kind: r.Kind, Tier: tier}, r.Names, r.Prefix})
	}
	rd := cfg.Classify.Read
	tier, _ := ParseTier(rd.Tier)
	c.read = Source{Kind: rd.Kind, Ref: rd.Ref, Tier: tier}
	c.bash = newBashClassifier(cfg.Classify.Bash)
	return c, nil
}

// ClassifyTool says whether a host tool brings content into the session that
// the user did not write, and at which tier. It looks at the tool name only.
//
// Web tools and every MCP tool are untrusted by default: an MCP server is
// third party code and its output is attacker influenced whenever it relays
// outside text, which the guard cannot tell apart from its own. Not classified
// here, on purpose: Bash, because whether its output is untrusted depends on
// the command, and Read, because it depends on the path, see [Classifier.ClassifyRead].
func (c *Classifier) ClassifyTool(toolName string) (Source, bool) {
	for _, r := range c.tools {
		if slices.Contains(r.names, toolName) || (r.prefix != "" && strings.HasPrefix(toolName, r.prefix)) {
			src := r.src
			src.Ref = toolName
			return src, true
		}
	}
	return Source{}, false
}

// ClassifyRead classifies a file read by path. A file outside the project is
// semi trusted by default: not attacker controlled, but not reviewed with the
// project either. The comparison is lexical on cleaned paths, so the caller
// must pass absolute paths and resolve symlinks first if it cares about them. A
// relative or unrelatable path is treated as outside, which errs toward more
// taint.
func (c *Classifier) ClassifyRead(path, projectDir string) (Source, bool) {
	if insideProject(path, projectDir) {
		return Source{}, false
	}
	return c.read, true
}

func insideProject(path, projectDir string) bool {
	return slashpath.Inside(path, projectDir)
}

// ClassifyTool classifies with the embedded default rules.
func ClassifyTool(toolName string) (Source, bool) {
	c, err := defaultClassifier()
	if err != nil {
		return Source{}, false
	}
	return c.ClassifyTool(toolName)
}

// ClassifyRead classifies with the embedded default rules.
func ClassifyRead(path, projectDir string) (Source, bool) {
	c, err := defaultClassifier()
	if err != nil {
		return Source{}, true // unreadable rules: treat the read as outside, which errs toward more taint
	}
	return c.ClassifyRead(path, projectDir)
}

func defaultClassifier() (*Classifier, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	return NewClassifier(cfg)
}
