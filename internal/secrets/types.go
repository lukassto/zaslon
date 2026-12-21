package secrets

// MaxInput is the number of leading bytes Redact scans by default. Input
// beyond it is not skipped silently: it is replaced by one visible placeholder
// with the rule id RuleOversize, which is the fail-closed answer for output
// that large.
//
// The value mirrors max_input in data/limits.yml, which is the source of
// truth and what the engine reads; a test keeps both equal. The constant
// exists only so existing callers keep compiling, new code sets
// Limits.MaxInput.
const MaxInput = 16 << 20

// Rule ids that are not tied to a credential format. They mirror system_rules
// in data/limits.yml; a test keeps both equal.
const (
	// RuleOversize marks bytes beyond MaxInput that were not scanned.
	RuleOversize = "oversize-unscanned"
	// RuleScanLimit marks the rest of a chunk after a rule hit its match cap.
	RuleScanLimit = "scan-limit"
	// RuleEnvDumpValue marks a random looking value of an environment dump.
	RuleEnvDumpValue = "env-dump-value"
)

// Finding locates one redacted span. It deliberately carries no text: a
// finding may be logged, hashed or sent to the policy layer, matched text must
// never travel with it.
type Finding struct {
	// Rule is the id of the rule that matched, as used in the placeholder.
	Rule string
	// Start and End are byte offsets into the original input, End exclusive.
	Start, End int
}

// PathMatch describes why a path or command is credential-class.
type PathMatch struct {
	// Rule is the stable id of the catalogue entry, for example
	// "aws-credentials". A glob that could expand to a credential name gets the
	// suffix "-glob".
	Rule string
	// Category groups rules for policy decisions and reports: "cloud", "ssh",
	// "browser", "keychain" and so on.
	Category string
	// Why is a short human readable reason that is safe to show to the user.
	Why string
	// Low marks entries that are weaker evidence (config files that only
	// sometimes hold secrets, shell rc files). The default policy does not ask
	// for them; a paranoid preset does.
	Low bool
	// Ambiguous marks a glob that holds only part of a catalogue name, such as
	// *key*.json against a key file name: it may or may not reach a
	// credential. Rules that deny on a private store skip it and the asking
	// credential rule keeps it, so the answer is ask, never deny.
	Ambiguous bool
}

// hit is a finding with the precedence used when merging.
type hit struct {
	Finding
	prio int
}
