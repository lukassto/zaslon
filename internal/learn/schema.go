package learn

import (
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
)

// Schema is the version of the JSON documents of `zaslon learn --format json`.
// Adding a field keeps it, removing or retyping one raises it. A client checks
// it first and treats a higher number as "do not use".
const Schema = 1

// Error codes of [ErrorBody]. They are stable identifiers, the message is text.
const (
	CodeUsage        = "usage"
	CodeNoLog        = "no_log"
	CodeInternal     = "internal"
	CodeBadInput     = "bad_input"
	CodeUnknown      = "unknown_suggestion"
	CodeNotValid     = "not_valid"
	CodeDismissed    = "dismissed"
	CodeRateLimited  = "rate_limited"
	CodeRefusedAgent = "refused_agent"
	CodeRefusedHook  = "refused_hook"
	CodeRefusedStdin = "refused_stdin"
	CodeStoreFull    = "store_full"
	CodeNotDismissed = "not_dismissed"
)

// SuggestionDoc is one suggestion as a client sees it.
type SuggestionDoc struct {
	// ID is stable across runs for the same rule, shape and project.
	ID           string `json:"id" schema:"required"`
	Rule         string `json:"rule" schema:"required"`
	Pack         string `json:"pack" schema:"required"`
	Shape        string `json:"shape" schema:"required"`
	Project      string `json:"project" schema:"required"`
	Tool         string `json:"tool" schema:"required"`
	Runs         int    `json:"runs" schema:"required"`
	DistinctDays int    `json:"distinct_days" schema:"required"`
	// FirstSeen and LastSeen are UTC, RFC 3339.
	FirstSeen string `json:"first_seen" schema:"required"`
	LastSeen  string `json:"last_seen" schema:"required"`
	// LifetimeSeconds is the lifetime of the learned approval that accepting makes.
	LifetimeSeconds int `json:"suggested_lifetime_seconds" schema:"required"`
	// Classify is set when accepting classifies a tool that tools.yml does not
	// list, as the named class, and creates no approval. The lifetime is then 0:
	// a classification stays until it is revoked.
	Classify string `json:"classify,omitempty"`
	// Reason says in a sentence what the evidence is.
	Reason string `json:"reason" schema:"required"`
	// WhySuggested says why this pattern may be suggested at all.
	WhySuggested Why `json:"why_suggested" schema:"required"`
}

// Why is the justification of a suggestion: the text and the numbers behind it.
type Why struct {
	Text       string `json:"text" schema:"required"`
	MinRuns    int    `json:"min_runs" schema:"required"`
	MinDays    int    `json:"min_distinct_days" schema:"required"`
	WindowDays int    `json:"window_days" schema:"required"`
}

// DismissedDoc is a dismissed suggestion.
type DismissedDoc struct {
	ID      string `json:"id" schema:"required"`
	Rule    string `json:"rule" schema:"required"`
	Shape   string `json:"shape" schema:"required"`
	Project string `json:"project" schema:"required"`
	At      string `json:"at" schema:"required"`
	// Until is empty for a dismissal without an end.
	Until string `json:"until,omitempty"`
	// Active is false once Until has passed.
	Active bool `json:"active" schema:"required"`
}

// ApprovalDoc is a learned approval.
type ApprovalDoc struct {
	ID         string `json:"id" schema:"required"`
	Kind       string `json:"kind" schema:"required"`
	Rule       string `json:"rule" schema:"required"`
	Shape      string `json:"shape" schema:"required"`
	Project    string `json:"project" schema:"required"`
	Created    string `json:"created" schema:"required"`
	Expires    string `json:"expires" schema:"required"`
	Suggestion string `json:"suggestion" schema:"required"`
	// InForce is false once it expired or the rules changed under it.
	InForce bool `json:"in_force" schema:"required"`
}

// ErrorBody is the error of a failed command.
type ErrorBody struct {
	Code    string `json:"code" schema:"required"`
	Message string `json:"message" schema:"required"`
}

// Document is the union of every output of `zaslon learn --format json`, for
// the JSON Schema. The command decides which members exist: `--suggest` has
// suggestions, `--match` has match, `--list` has suggestions, dismissed and
// approvals, `--apply` has approval, `--dismiss` has dismissed_one, `--undismiss`
// has undismissed, and a failure has error.
type Document struct {
	Schema      int             `json:"schema" schema:"required"`
	Suggestions []SuggestionDoc `json:"suggestions,omitempty"`
	// Match is null when no suggestion fits the call. The schema marks it
	// nullable.
	Match        *SuggestionDoc `json:"match,omitempty" schema:"nullable"`
	Dismissed    []DismissedDoc `json:"dismissed,omitempty"`
	Approvals    []ApprovalDoc  `json:"approvals,omitempty"`
	Approval     *ApprovalDoc   `json:"approval,omitempty"`
	DismissedOne *DismissedDoc  `json:"dismissed_one,omitempty"`
	Undismissed  string         `json:"undismissed,omitempty"`
	Error        *ErrorBody     `json:"error,omitempty"`
}

// The encoders of the commands. They fix which members are always present,
// even when empty, which omitempty on [Document] cannot.
type (
	// SuggestOut is the output of `--suggest --format json`.
	SuggestOut struct {
		Schema      int             `json:"schema"`
		Suggestions []SuggestionDoc `json:"suggestions"`
	}
	// MatchOut is the output of `--match`: Match is null for no match.
	MatchOut struct {
		Schema int            `json:"schema"`
		Match  *SuggestionDoc `json:"match"`
	}
	// ListOut is the output of `--list`.
	ListOut struct {
		Schema      int             `json:"schema"`
		Suggestions []SuggestionDoc `json:"suggestions"`
		Dismissed   []DismissedDoc  `json:"dismissed"`
		Approvals   []ApprovalDoc   `json:"approvals"`
	}
	// ApplyOut is the output of `--apply`.
	ApplyOut struct {
		Schema   int         `json:"schema"`
		Approval ApprovalDoc `json:"approval"`
		// Grace is set when the client passed --grace-fd and a new window was
		// opened.
		Grace *GraceDoc `json:"grace,omitempty"`
	}
	// GraceDoc is a grace token for an approval client: it keeps the token in
	// memory and hands it back through --grace-fd until Expires.
	GraceDoc struct {
		Token   string `json:"token"`
		Expires string `json:"expires"`
	}
	// DismissOut is the output of `--dismiss`.
	DismissOut struct {
		Schema       int          `json:"schema"`
		DismissedOne DismissedDoc `json:"dismissed_one"`
	}
	// UndismissOut is the output of `--undismiss`.
	UndismissOut struct {
		Schema      int    `json:"schema"`
		Undismissed string `json:"undismissed"`
	}
	// ErrorOut is the output of a failure.
	ErrorOut struct {
		Schema int       `json:"schema"`
		Error  ErrorBody `json:"error"`
	}
)

// ToolOf returns the tool a shape belongs to: its first word.
func ToolOf(shape string) string {
	tool, _, _ := strings.Cut(shape, " ")
	return tool
}

// Doc renders a suggestion. The texts come from the message catalogue, the
// caller renders them.
func Doc(s Suggestion, cfg Config, ac approval.Config, reason, why string) SuggestionDoc {
	return SuggestionDoc{
		ID: s.ID, Rule: s.Scope.Value, Pack: ac.Pack(s.Scope.Value), Shape: s.Shape, Project: s.Project, Tool: ToolOf(s.Shape),
		Runs: s.Ran, DistinctDays: s.Days, FirstSeen: s.First.UTC().Format(time.RFC3339), LastSeen: s.Last.UTC().Format(time.RFC3339),
		LifetimeSeconds: int(s.Learned / time.Second), Classify: s.Class, Reason: reason,
		WhySuggested: Why{Text: why, MinRuns: cfg.MinCount, MinDays: cfg.MinDistinctDays, WindowDays: cfg.WindowDays},
	}
}

// FindSuggestion returns the suggestion of a rule, shape and project.
func (r Result) FindSuggestion(rule, shape, project string) (Suggestion, bool) {
	for _, s := range r.Suggestions {
		if s.Scope.Value == rule && s.Shape == shape && s.Project == project {
			return s, true
		}
	}
	return Suggestion{}, false
}

// FindID returns the suggestion with an id.
func (r Result) FindID(id string) (Suggestion, bool) {
	for _, s := range r.Suggestions {
		if s.ID == id {
			return s, true
		}
	}
	return Suggestion{}, false
}

// More error codes of the client channel.
const (
	CodeFactorRequired = "factor_required"
	CodeAuditOff       = "audit_unavailable"
)
