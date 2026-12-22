package uiapi

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Error codes of the API. The list is the enum of the Error definition in the
// contract, and a test keeps the two equal.
const (
	CodeBadRequest       = "bad_request"
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeReadOnly         = "read_only"
	CodeCSRF             = "csrf"
	CodeHost             = "host"
	CodeOrigin           = "origin"
	CodeNotFound         = "not_found"
	CodeConflict         = "conflict"
	CodePresenceRequired = "presence_required"
	CodePresenceDenied   = "presence_denied"
	CodeRefused          = "refused"
	CodeRateLimited      = "rate_limited"
	CodeUnavailable      = "unavailable"
	CodeTooLarge         = "too_large"
	CodeTimeout          = "timeout"
	CodeInternal         = "internal"
)

// statusOf maps a code to its HTTP status, as documented in dashboard-api.md.
// The values are plain numbers because this package must not import net/http.
func statusOf() map[string]int {
	return map[string]int{
		CodeBadRequest: 400, CodeUnauthorized: 401, CodeForbidden: 403, CodeReadOnly: 403, CodeCSRF: 403, CodeOrigin: 403, CodeHost: 421,
		CodeNotFound: 404, CodeConflict: 409, CodePresenceRequired: 403, CodePresenceDenied: 403, CodeRefused: 403, CodeRateLimited: 429,
		CodeUnavailable: 503, CodeTooLarge: 413, CodeTimeout: 504, CodeInternal: 500,
	}
}

// Codes returns every error code.
func Codes() []string {
	codes := statusOf()
	out := make([]string, 0, len(codes))
	for c := range codes {
		out = append(out, c)
	}
	return out
}

// Error is a failure with a stable code. Backends return it, the server turns
// it into the Error body and the status of the code.
type Error struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Fail makes an Error.
func Fail(code, message string) *Error { return &Error{Code: code, Message: message} }

// HTTPStatus returns the status of an error: the one of its code, or 500 for
// an error that is not an *Error.
func HTTPStatus(err error) int {
	var e *Error
	if errors.As(err, &e) {
		if s, ok := statusOf()[e.Code]; ok {
			return s
		}
	}
	return 500
}

// Body returns the response body of an error. An error that is not an *Error
// becomes an internal one without its text, so no detail leaks to the page.
func Body(err error) ErrorBody {
	var e *Error
	if errors.As(err, &e) {
		return ErrorBody{Error: ErrorDetail{Code: e.Code, Message: e.Message, Details: e.Details}}
	}
	return ErrorBody{Error: ErrorDetail{Code: CodeInternal, Message: "internal error"}}
}

// Actor is who asks for a change: one dashboard session. Grace holds the token
// of the presence window of that session. It lives only in memory.
type Actor struct {
	Session string
	Grace   *Grace
}

// Grace is the token of a presence grace window and its end. Handlers of one
// session run in parallel, so the fields are behind a lock.
type Grace struct {
	mu      sync.Mutex
	token   string
	expires time.Time
}

// Get returns the token and the end of the window.
func (g *Grace) Get() (string, time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.token, g.expires
}

// Set replaces the token and the end of the window.
func (g *Grace) Set(token string, expires time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.token, g.expires = token, expires
}

// Query holds the parameters of a list request.
type Query map[string]string

// Reads is what the pages read. Every method is free of side effects on the
// state of the guard.
type Reads interface {
	Session(ctx context.Context) (IndexStatus, error)
	Overview(ctx context.Context, days int) (Overview, error)
	NeedsYou(ctx context.Context) (NeedsYou, error)
	Activity(ctx context.Context, q Query) (ActivityList, error)
	EventDetail(ctx context.Context, id string) (EventDetail, error)
	Sessions(ctx context.Context, q Query) (SessionList, error)
	SessionDetail(ctx context.Context, id string) (SessionDetail, error)
	Approvals(ctx context.Context, all bool) (ApprovalList, error)
	Learn(ctx context.Context) (LearnState, error)
	LearnEvidence(ctx context.Context, id string) (LearnEvidence, error)
	Rules(ctx context.Context) (RuleList, error)
	PolicyFile(ctx context.Context) (PolicyFile, error)
	ValidateRules(ctx context.Context, text string) (RuleValidation, error)
	TryRule(ctx context.Context, in RuleTryRequest) (RuleTry, error)
	ReplayDiff(ctx context.Context, in ReplayDiffRequest) (ReplayDiff, error)
	// RuleFromEvent drafts a rule for one recorded call. It writes nothing.
	RuleFromEvent(ctx context.Context, in RuleFromEventRequest) (RuleFromEvent, error)
	QueryViews(ctx context.Context) (QueryViews, error)
	Query(ctx context.Context, in QueryRequest) (QueryResult, error)
	Health(ctx context.Context) (Health, error)
	LogTail(ctx context.Context, q Query) (LogTail, error)
	Settings(ctx context.Context) (Settings, error)
	ThemeCSS(ctx context.Context) (string, error)
	Subscribe(ctx context.Context) (<-chan LiveMessage, error)
	// Search takes q, group (rule or session), cursor and limit.
	Search(ctx context.Context, q Query) (SearchResults, error)
	SearchSynonyms(ctx context.Context) (SearchSynonyms, error)
	// Export prepares the download of every event the filters select, up to
	// the export cap. It counts first, so the server can state the size in
	// headers before the first row is written.
	Export(ctx context.Context, q Query) (ExportJob, error)
	ThemePresets(ctx context.Context) (ThemePresets, error)
	ReleasePreview(ctx context.Context, in CreateRelease) (ReleasePreview, error)
	PolicyVersions(ctx context.Context) (PolicyVersions, error)
	RuleDetail(ctx context.Context, id string) (RuleDetail, error)
	LearnReplay(ctx context.Context, id string) (LearnReplay, error)
	Notify(ctx context.Context) (Notify, error)
	TrustedHosts(ctx context.Context) (TrustedHostList, error)
	// CheckTrustedHost judges a pattern with the rules of the hook. It writes nothing.
	CheckTrustedHost(ctx context.Context, pattern string) (TrustedHostCheckResult, error)
	TaintedSessions(ctx context.Context) (TaintList, error)
	Grants(ctx context.Context) (GrantList, error)
	// CheckGrant judges a grant with the rules of the command line. It writes nothing.
	CheckGrant(ctx context.Context, in GrantCheck) (GrantCheckResult, error)
}

// Writes is what the pages change. Each call goes through the guard commands
// and their proof of presence. The server calls these only for an armed session.
type Writes interface {
	CreateRelease(ctx context.Context, who *Actor, in CreateRelease) (ApprovalResult, error)
	// Later puts a waiting item off for some hours. It changes only the state of the dashboard and needs no proof of presence.
	Later(ctx context.Context, who *Actor, id string, hours int) (NeedsYou, error)
	Revoke(ctx context.Context, who *Actor, id string) (Revoked, error)
	ApplyLearn(ctx context.Context, who *Actor, id string) (ApprovalResult, error)
	Dismiss(ctx context.Context, who *Actor, id string, days int) (LearnState, error)
	Undismiss(ctx context.Context, who *Actor, id string) (LearnState, error)
	SavePolicy(ctx context.Context, who *Actor, in PolicySave) (PolicySaved, error)
	SaveSettings(ctx context.Context, who *Actor, in SettingsSave) (Settings, error)
	CreateApproval(ctx context.Context, who *Actor, in CreateApproval) (ApprovalResult, error)
	RestorePolicy(ctx context.Context, who *Actor, id string) (PolicySaved, error)
	UploadLogo(ctx context.Context, who *Actor, contentType string, body []byte) (LogoResult, error)
	SaveNotify(ctx context.Context, who *Actor, in NotifySave) (Notify, error)
	TestNotify(ctx context.Context, who *Actor, channel string, digest bool) (NotifyTestResult, error)
	AddTrustedHost(ctx context.Context, who *Actor, in TrustedHostAdd) (TrustedHostResult, error)
	RemoveTrustedHost(ctx context.Context, who *Actor, pattern string) (TrustedHostRemoved, error)
	SaveTrustedHostNote(ctx context.Context, who *Actor, in TrustedHostNote) (TrustedHostResult, error)
	ReleaseSession(ctx context.Context, who *Actor, id string, in ReleaseSession) (ReleaseSessionResult, error)
	AddGrant(ctx context.Context, who *Actor, in GrantAdd) (GrantResult, error)
	ExtendGrant(ctx context.Context, who *Actor, in GrantExtend) (GrantResult, error)
	RevokeGrant(ctx context.Context, who *Actor, id string) (GrantRevoked, error)
}

// LiveMessage is one message of the live feed. Exactly one member is set.
type LiveMessage struct {
	Event  *LiveEvent
	Status *LiveStatus
}
