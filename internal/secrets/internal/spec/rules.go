package spec

// Allow is one allowlist block. It mirrors the upstream gitleaks model minus
// paths, which tool output does not have. Any single entry that matches allows
// the candidate.
type Allow struct {
	// Regexes are matched against the part named by Target.
	Regexes []string `yaml:"regexes,omitempty" json:"regexes,omitempty"`
	// SecretSHA256 holds hex digests of known example secrets, so the data does
	// not carry secret-shaped literals.
	SecretSHA256 []string `yaml:"secret_sha256,omitempty" json:"secret_sha256,omitempty"`
	// Stopwords are lower case substrings of the secret that mark it as benign.
	Stopwords []string `yaml:"stopwords,omitempty" json:"stopwords,omitempty"`
	// Target is "" or "secret", "match" (the whole regex match) or "line".
	Target string `yaml:"target,omitempty" json:"target,omitempty"`
}

// Rule is the static description of one redaction rule.
type Rule struct {
	// ID is the stable rule id used in placeholders and findings.
	ID string `yaml:"id" json:"id"`
	// Desc is the human readable description, never shown with matched text.
	Desc string `yaml:"desc" json:"desc"`
	// Pattern is an RE2 expression. The secret is capture group Group, or the
	// first non-empty group, or the whole match when there are no groups.
	Pattern string `yaml:"pattern" json:"pattern"`
	// Keywords are lower case literals of which at least one must occur in the
	// text before the regex runs. Empty means always run.
	Keywords []string `yaml:"keywords,omitempty" json:"keywords,omitempty"`
	// Entropy is the minimum Shannon entropy (bits per byte) the secret must
	// exceed. Zero disables the check.
	Entropy float64 `yaml:"entropy,omitempty" json:"entropy,omitempty"`
	// Group selects the secret capture group, zero for automatic.
	Group int `yaml:"group,omitempty" json:"group,omitempty"`
	// Allow lists allowlists that suppress a candidate.
	Allow []Allow `yaml:"allow,omitempty" json:"allow,omitempty"`
	// Seeded runs the pattern only on a window that starts at each keyword
	// occurrence. The pattern must then begin with ^ and with the keyword.
	Seeded bool `yaml:"seeded,omitempty" json:"seeded,omitempty"`
	// Prio is "generic", "context" or "specific" (the default).
	Prio string `yaml:"prio,omitempty" json:"prio,omitempty"`
	// Post names a candidate check, see PostNames.
	Post string `yaml:"post,omitempty" json:"post,omitempty"`
}

// ExtraRules is the content of rules_extra.yml.
type ExtraRules struct {
	Rules []Rule `yaml:"rules"`
}

// Exclusion records an upstream rule that the generator left out and why.
type Exclusion struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// GenRules is the content of rules_gen.json, written by the generator.
type GenRules struct {
	// Source names the upstream release, for example "gitleaks v8.30.1".
	Source string `json:"source"`
	// InputSHA256 is the digest of the upstream file the data was made from.
	InputSHA256 string `json:"input_sha256"`
	// Excluded lists upstream rules that were left out.
	Excluded []Exclusion `json:"excluded"`
	// GlobalAllow is the upstream global allowlist without its path entries.
	GlobalAllow Allow `json:"global_allow"`
	// Rules are the converted upstream rules, sorted by id.
	Rules []Rule `json:"rules"`
}

// PostNames lists the candidate checks a rule may name in Post.
func PostNames() []string {
	return []string{
		"header-value", "cookie", "require-digit", "basic-auth", "url-password",
		"npmrc", "not-reference", "flag", "assignment", "name-value-pair",
	}
}

// Allow targets.
const (
	TargetSecret = "secret"
	TargetMatch  = "match"
	TargetLine   = "line"
)

// Rule priorities by name.
const (
	PrioGeneric  = "generic"
	PrioContext  = "context"
	PrioSpecific = "specific"
)
