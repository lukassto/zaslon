package uiserver

import (
	"context"
	"io"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// fakeBackend answers every route with a small valid document, so the tests
// can check the routes, the checks of the gate and the schema without a guard.
type fakeBackend struct {
	changes      int
	lastLogoType string
	draftSeen    string
	// lang is the language wish of the last needs-you request.
	lang uiapi.Lang
}

var (
	_ uiapi.Reads  = (*fakeBackend)(nil)
	_ uiapi.Writes = (*fakeBackend)(nil)
)

const ts = "2026-12-13T10:00:00Z"

func idx() uiapi.IndexStatus { return uiapi.IndexStatus{State: "ready", Entries: 1} }

func ev() uiapi.Event {
	return uiapi.Event{ID: "1", Time: ts, Event: "pre", Tool: "Bash", Verdict: "ask"}
}

func appr() uiapi.ApprovalItem {
	return uiapi.ApprovalItem{ID: "a1", Kind: "typed", Created: ts, Expires: ts}
}

func sugg() uiapi.Suggestion { return uiapi.Suggestion{ID: "s1", FirstSeen: ts, LastSeen: ts} }

func bd() uiapi.Breakdown { return uiapi.Breakdown{Dimension: "rule", Buckets: []uiapi.Bucket{}} }

func (f *fakeBackend) Session(context.Context) (uiapi.IndexStatus, error) { return idx(), nil }
func (f *fakeBackend) Overview(context.Context, int) (uiapi.Overview, error) {
	return uiapi.Overview{
		Since: ts, Until: ts, Days: 7, Series: []uiapi.Day{}, Index: idx(),
		Breakdowns: uiapi.Breakdowns{Rules: bd(), Tools: bd(), Projects: bd(), Verdicts: bd(), DecidedBy: bd()},
	}, nil
}

func (f *fakeBackend) NeedsYou(ctx context.Context) (uiapi.NeedsYou, error) {
	f.lang = uiapi.LangFrom(ctx)
	return uiapi.NeedsYou{Items: []uiapi.NeedItem{{ID: "n1", Kind: "learn_suggestion", Severity: "info", Created: ts, Actions: []string{"approve"}, Evidence: []uiapi.EvidenceRow{}}}}, nil
}

func (f *fakeBackend) Activity(context.Context, uiapi.Query) (uiapi.ActivityList, error) {
	return uiapi.ActivityList{Items: []uiapi.Event{ev()}, Index: idx(), Series: []uiapi.Hour{}, Facets: uiapi.Facets{Verdict: []uiapi.Count{}, Tool: []uiapi.Count{}, Rule: []uiapi.Count{}, Project: []uiapi.Count{}, Event: []uiapi.Count{}, DecidedBy: []uiapi.Count{}, Agent: []uiapi.Count{}, Subagent: []uiapi.Count{}, Session: []uiapi.Count{}, ConfirmedBy: []uiapi.Count{}}}, nil
}

func (f *fakeBackend) EventDetail(context.Context, string) (uiapi.EventDetail, error) {
	return uiapi.EventDetail{Event: ev(), Explain: uiapi.Explain{Related: []uiapi.Event{}}}, nil
}

func (f *fakeBackend) row() uiapi.SessionRow {
	return uiapi.SessionRow{ID: "s", First: ts, Last: ts, Projects: []string{}, Hosts: []string{}, SubagentTypes: []string{}}
}

func (f *fakeBackend) Sessions(context.Context, uiapi.Query) (uiapi.SessionList, error) {
	return uiapi.SessionList{Items: []uiapi.SessionRow{f.row()}}, nil
}

func (f *fakeBackend) SessionDetail(context.Context, string) (uiapi.SessionDetail, error) {
	return uiapi.SessionDetail{Session: f.row(), Lanes: []uiapi.Lane{}, Events: []uiapi.Event{}}, nil
}

func (f *fakeBackend) Approvals(context.Context, bool) (uiapi.ApprovalList, error) {
	return uiapi.ApprovalList{Items: []uiapi.ApprovalItem{appr()}, History: []uiapi.ApprovalHistoryItem{}}, nil
}

func (f *fakeBackend) Learn(context.Context) (uiapi.LearnState, error) {
	return uiapi.LearnState{Suggestions: []uiapi.Suggestion{sugg()}, Dismissed: []uiapi.Dismissed{}, Approvals: []uiapi.ApprovalItem{}, HeldBack: []uiapi.HeldBack{}}, nil
}

func (f *fakeBackend) LearnEvidence(context.Context, string) (uiapi.LearnEvidence, error) {
	return uiapi.LearnEvidence{Suggestion: sugg(), PerDay: []uiapi.DayCount{}, Events: []uiapi.Event{}}, nil
}

func (f *fakeBackend) Rules(context.Context) (uiapi.RuleList, error) {
	return uiapi.RuleList{Rules: []uiapi.RuleInfo{}, Packs: []uiapi.PackInfo{}}, nil
}

func (f *fakeBackend) PolicyFile(context.Context) (uiapi.PolicyFile, error) {
	return uiapi.PolicyFile{}, nil
}

func (f *fakeBackend) ValidateRules(_ context.Context, text string) (uiapi.RuleValidation, error) {
	f.draftSeen = text
	return uiapi.RuleValidation{OK: true, Errors: []uiapi.RuleError{}}, nil
}

func (f *fakeBackend) TryRule(context.Context, uiapi.RuleTryRequest) (uiapi.RuleTry, error) {
	return uiapi.RuleTry{Verdict: "ask", CurrentVerdict: "ask", Layers: []uiapi.Layer{}}, nil
}

func (f *fakeBackend) ReplayDiff(context.Context, uiapi.ReplayDiffRequest) (uiapi.ReplayDiff, error) {
	return uiapi.ReplayDiff{Examples: []uiapi.ReplayExample{}}, nil
}

func (f *fakeBackend) RuleFromEvent(_ context.Context, in uiapi.RuleFromEventRequest) (uiapi.RuleFromEvent, error) {
	return uiapi.RuleFromEvent{Event: in.Event, Verdicts: []string{}, Scopes: []string{}, Widths: []string{}}, nil
}

func (f *fakeBackend) QueryViews(context.Context) (uiapi.QueryViews, error) {
	return uiapi.QueryViews{Views: []uiapi.View{}, MaxRows: 10, TimeoutMs: 1000}, nil
}

func (f *fakeBackend) Query(context.Context, uiapi.QueryRequest) (uiapi.QueryResult, error) {
	return uiapi.QueryResult{Columns: []string{}, Rows: [][]any{}}, nil
}

func (f *fakeBackend) Health(context.Context) (uiapi.Health, error) {
	return uiapi.Health{Checks: []uiapi.Check{}, Latency: uiapi.Latency{Series: []uiapi.LatencyPoint{}}, Index: idx()}, nil
}

func (f *fakeBackend) LogTail(context.Context, uiapi.Query) (uiapi.LogTail, error) {
	return uiapi.LogTail{Lines: []uiapi.LogLine{}}, nil
}

func (f *fakeBackend) settings() uiapi.Settings {
	return uiapi.Settings{IdleTimeoutMinutes: 30, LogLevel: "warn", Language: "system", DefaultRangeDays: 7, Fields: map[string]uiapi.SettingValue{}}
}
func (f *fakeBackend) Settings(context.Context) (uiapi.Settings, error) { return f.settings(), nil }
func (f *fakeBackend) ThemeCSS(context.Context) (string, error) {
	return ":root { --c-accent: red; }\n", nil
}

func (f *fakeBackend) Later(ctx context.Context, _ *uiapi.Actor, _ string, _ int) (uiapi.NeedsYou, error) {
	f.changes++
	return f.NeedsYou(ctx)
}

func (f *fakeBackend) Subscribe(ctx context.Context) (<-chan uiapi.LiveMessage, error) {
	ch := make(chan uiapi.LiveMessage, 1)
	e := uiapi.LiveEvent{Event: ev()}
	ch <- uiapi.LiveMessage{Event: &e}
	go func() { <-ctx.Done(); close(ch) }()
	return ch, nil
}

func (f *fakeBackend) ThemePresets(context.Context) (uiapi.ThemePresets, error) {
	return uiapi.ThemePresets{Presets: []uiapi.ThemePreset{{ID: "dark", Label: "dark", Modes: []string{"dark"}}}}, nil
}

func (f *fakeBackend) ReleasePreview(context.Context, uiapi.CreateRelease) (uiapi.ReleasePreview, error) {
	return uiapi.ReleasePreview{Examples: []uiapi.Event{}}, nil
}

func (f *fakeBackend) PolicyVersions(context.Context) (uiapi.PolicyVersions, error) {
	return uiapi.PolicyVersions{Items: []uiapi.PolicyVersion{}}, nil
}

func (f *fakeBackend) RuleDetail(context.Context, string) (uiapi.RuleDetail, error) {
	return uiapi.RuleDetail{
		Rule: uiapi.RuleInfo{ID: "git.x", Pack: "git", Verdict: "ask", Source: "builtin", Layer: "embedded"}, Hits: uiapi.RuleHits{PerDay: []uiapi.DayCount{}},
		Tags: []string{}, Examples: uiapi.RuleExamples{Match: []string{}, NotMatch: []string{}},
	}, nil
}

func (f *fakeBackend) LearnReplay(context.Context, string) (uiapi.LearnReplay, error) {
	return uiapi.LearnReplay{Examples: []uiapi.Event{}}, nil
}

func (f *fakeBackend) Notify(context.Context) (uiapi.Notify, error) {
	return uiapi.Notify{
		NotifyDoc: uiapi.NotifyDoc{Channels: []uiapi.NotifyChannel{}, Routes: []uiapi.NotifyRoute{}, Quiet: uiapi.NotifyQuiet{Allow: []string{}}, Rate: uiapi.NotifyRate{Max: 10, PerSeconds: 3600}},
		State:     []uiapi.NotifyChannelState{}, Kinds: []string{}, Types: []uiapi.NotifyType{}, Weekdays: []string{},
	}, nil
}

func (f *fakeBackend) SaveNotify(ctx context.Context, _ *uiapi.Actor, _ uiapi.NotifySave) (uiapi.Notify, error) {
	f.changes++
	return f.Notify(ctx)
}

func (f *fakeBackend) TestNotify(context.Context, *uiapi.Actor, string, bool) (uiapi.NotifyTestResult, error) {
	f.changes++
	return uiapi.NotifyTestResult{OK: true}, nil
}

func (f *fakeBackend) CreateRelease(context.Context, *uiapi.Actor, uiapi.CreateRelease) (uiapi.ApprovalResult, error) {
	f.changes++
	return uiapi.ApprovalResult{Approval: appr()}, nil
}

func (f *fakeBackend) Revoke(_ context.Context, _ *uiapi.Actor, id string) (uiapi.Revoked, error) {
	f.changes++
	return uiapi.Revoked{Revoked: id}, nil
}

func (f *fakeBackend) ApplyLearn(context.Context, *uiapi.Actor, string) (uiapi.ApprovalResult, error) {
	f.changes++
	return uiapi.ApprovalResult{Approval: appr()}, nil
}

func (f *fakeBackend) Dismiss(ctx context.Context, _ *uiapi.Actor, _ string, _ int) (uiapi.LearnState, error) {
	f.changes++
	return f.Learn(ctx)
}

func (f *fakeBackend) Undismiss(ctx context.Context, _ *uiapi.Actor, _ string) (uiapi.LearnState, error) {
	f.changes++
	return f.Learn(ctx)
}

func (f *fakeBackend) SavePolicy(context.Context, *uiapi.Actor, uiapi.PolicySave) (uiapi.PolicySaved, error) {
	f.changes++
	return uiapi.PolicySaved{Hash: "h"}, nil
}

func (f *fakeBackend) SaveSettings(context.Context, *uiapi.Actor, uiapi.SettingsSave) (uiapi.Settings, error) {
	f.changes++
	return f.settings(), nil
}

func (f *fakeBackend) CreateApproval(context.Context, *uiapi.Actor, uiapi.CreateApproval) (uiapi.ApprovalResult, error) {
	f.changes++
	return uiapi.ApprovalResult{Approval: appr()}, nil
}

func (f *fakeBackend) RestorePolicy(context.Context, *uiapi.Actor, string) (uiapi.PolicySaved, error) {
	f.changes++
	return uiapi.PolicySaved{Hash: "h"}, nil
}

func (f *fakeBackend) UploadLogo(_ context.Context, _ *uiapi.Actor, ct string, _ []byte) (uiapi.LogoResult, error) {
	f.changes++
	f.lastLogoType = ct
	return uiapi.LogoResult{DataURL: "data:image/png;base64,AA==", Note: "ok"}, nil
}

func (f *fakeBackend) Search(context.Context, uiapi.Query) (uiapi.SearchResults, error) {
	return uiapi.SearchResults{Groups: []uiapi.SearchGroup{}}, nil
}

func (f *fakeBackend) SearchSynonyms(context.Context) (uiapi.SearchSynonyms, error) {
	return uiapi.SearchSynonyms{Synonyms: map[string][]string{"k8s": {"kubectl"}}}, nil
}

func (f *fakeBackend) Export(_ context.Context, q uiapi.Query) (uiapi.ExportJob, error) {
	if q["format"] == "bad" {
		return uiapi.ExportJob{}, uiapi.Fail(uiapi.CodeBadRequest, "format is jsonl or csv")
	}
	if q["format"] == "bundle" {
		if q["verdict"] == "none" {
			e := uiapi.Fail(uiapi.CodeConflict, "no anchor exists yet")
			e.Details = map[string]any{"reason": "no_anchor"}
			return uiapi.ExportJob{}, e
		}
		return uiapi.ExportJob{
			ContentType: "application/json", Filename: "zaslon-audit-bundle.json", Total: 3, Rows: 1, Truncated: true,
			Write: func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, "{\"format\":\"bundle\"}\n")
				return err
			},
		}, nil
	}
	return uiapi.ExportJob{
		ContentType: "application/x-ndjson", Filename: "zaslon-activity.jsonl", Total: 3, Rows: 1, Truncated: true,
		Write: func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, "{\"id\":\"1\"}\n")
			return err
		},
	}, nil
}

func (f *fakeBackend) TrustedHosts(context.Context) (uiapi.TrustedHostList, error) {
	return uiapi.TrustedHostList{Items: []uiapi.TrustedHost{}}, nil
}

func (f *fakeBackend) CheckTrustedHost(_ context.Context, p string) (uiapi.TrustedHostCheckResult, error) {
	return uiapi.TrustedHostCheckResult{State: "ok", Canonical: p, Type: "host"}, nil
}

func (f *fakeBackend) TaintedSessions(context.Context) (uiapi.TaintList, error) {
	return uiapi.TaintList{Items: []uiapi.TaintedSession{}}, nil
}

func (f *fakeBackend) AddTrustedHost(_ context.Context, _ *uiapi.Actor, in uiapi.TrustedHostAdd) (uiapi.TrustedHostResult, error) {
	f.changes++
	return uiapi.TrustedHostResult{Host: uiapi.TrustedHost{Pattern: in.Pattern, Type: "host"}}, nil
}

func (f *fakeBackend) RemoveTrustedHost(_ context.Context, _ *uiapi.Actor, p string) (uiapi.TrustedHostRemoved, error) {
	f.changes++
	return uiapi.TrustedHostRemoved{Removed: p}, nil
}

func (f *fakeBackend) SaveTrustedHostNote(_ context.Context, _ *uiapi.Actor, in uiapi.TrustedHostNote) (uiapi.TrustedHostResult, error) {
	f.changes++
	return uiapi.TrustedHostResult{Host: uiapi.TrustedHost{Pattern: in.Pattern, Type: "host", Note: in.Note}}, nil
}

func (f *fakeBackend) ReleaseSession(_ context.Context, _ *uiapi.Actor, id string, _ uiapi.ReleaseSession) (uiapi.ReleaseSessionResult, error) {
	f.changes++
	return uiapi.ReleaseSessionResult{Released: id}, nil
}

func (f *fakeBackend) Grants(context.Context) (uiapi.GrantList, error) {
	return uiapi.GrantList{Items: []uiapi.GrantItem{}, Expired: []uiapi.GrantItem{}, SuggestScopes: []string{}}, nil
}

func (f *fakeBackend) CheckGrant(context.Context, uiapi.GrantCheck) (uiapi.GrantCheckResult, error) {
	return uiapi.GrantCheckResult{OK: true, Globs: []uiapi.GrantGlobCheck{}, Broad: []string{}, Lowers: []string{}, Rules: []string{}}, nil
}

func (f *fakeBackend) AddGrant(context.Context, *uiapi.Actor, uiapi.GrantAdd) (uiapi.GrantResult, error) {
	f.changes++
	return uiapi.GrantResult{Grant: aGrant()}, nil
}

func (f *fakeBackend) ExtendGrant(context.Context, *uiapi.Actor, uiapi.GrantExtend) (uiapi.GrantResult, error) {
	f.changes++
	return uiapi.GrantResult{Grant: aGrant()}, nil
}

func (f *fakeBackend) RevokeGrant(_ context.Context, _ *uiapi.Actor, id string) (uiapi.GrantRevoked, error) {
	f.changes++
	return uiapi.GrantRevoked{Revoked: id}, nil
}

func aGrant() uiapi.GrantItem {
	return uiapi.GrantItem{ID: "abcdef0123456789", Scope: "~/work", ScopeDir: "/home/u/work", Globs: []string{"AGENTS.md"}, Lowers: []string{"instructions"}, Rules: []string{}, State: "active", Created: ts}
}
