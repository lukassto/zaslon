package uiapp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// needsState remembers the items the owner put off. It is the dashboard's own
// file and holds ids and times, nothing else.
type needsState struct {
	Snoozed map[string]string `json:"snoozed"`
}

func (b *Backend) needsPath() string {
	return filepath.Join(b.deps.Paths.StateDir, b.cfg.Needs.StateFile)
}

func (b *Backend) readNeeds() needsState {
	st := needsState{Snoozed: map[string]string{}}
	if raw, err := b.deps.Files.ReadFile(b.needsPath()); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	if st.Snoozed == nil {
		st.Snoozed = map[string]string{}
	}
	return st
}

// NeedsYou collects what waits for the owner: learn suggestions, releases that
// end soon, sessions that saw untrusted content, and failing health checks.
func (b *Backend) NeedsYou(ctx context.Context) (uiapi.NeedsYou, error) {
	now := b.deps.Now()
	items := []uiapi.NeedItem{}
	if l, err := b.Learn(ctx); err == nil {
		for _, s := range l.Suggestions {
			items = append(items, uiapi.NeedItem{
				ID: "learn:" + s.ID, Kind: "learn_suggestion", Severity: "info", Title: s.Shape, Detail: s.Reason, Project: s.Project,
				Created: s.LastSeen, Ref: uiapi.NeedRef{Type: "suggestion", ID: s.ID}, Actions: []string{"approve", "dismiss", "later", "review"},
				Evidence: []uiapi.EvidenceRow{{Label: "Ran", Value: itoa(s.Runs) + " times on " + itoa(s.DistinctDays) + " days"}, {Label: "Rule", Value: s.Rule}, {Label: "Lifetime", Value: itoa(s.SuggestedLifetimeSeconds/86400) + " days"}},
			})
		}
	}
	items = append(items, b.expiring(ctx, now)...)
	items = append(items, b.taintItems(ctx, now)...)
	st := b.readNeeds()
	out := uiapi.NeedsYou{Items: []uiapi.NeedItem{}}
	for _, it := range items {
		if until, ok := st.Snoozed[it.ID]; ok {
			if t, err := time.Parse(time.RFC3339, until); err == nil && now.Before(t) {
				out.Snoozed++
				continue
			}
		}
		out.Items = append(out.Items, it)
	}
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Severity > out.Items[j].Severity })
	if len(out.Items) > b.cfg.Needs.MaxItems {
		out.Items = out.Items[:b.cfg.Needs.MaxItems]
	}
	return out, nil
}

func (b *Backend) expiring(ctx context.Context, now time.Time) []uiapi.NeedItem {
	var out []uiapi.NeedItem
	list, err := b.Approvals(ctx, false)
	if err != nil {
		return out
	}
	limit := int((time.Duration(b.cfg.Needs.ExpiringHours) * time.Hour).Seconds())
	for _, a := range list.Items {
		if a.Kind == "release" && a.SecondsLeft <= limit {
			out = append(out, uiapi.NeedItem{
				ID: "release:" + a.ID, Kind: "release_expiring", Severity: "warn", Title: "A release ends soon", Detail: a.Release.Dir + a.Release.Session,
				Project: a.Project, Created: now.UTC().Format(time.RFC3339), Ref: uiapi.NeedRef{Type: "approval", ID: a.ID}, Actions: []string{"open", "revoke", "later"},
				Evidence: []uiapi.EvidenceRow{{Label: "Ends in", Value: itoa(a.SecondsLeft/60) + " minutes"}},
			})
		}
	}
	return out
}

func (b *Backend) taintItems(ctx context.Context, now time.Time) []uiapi.NeedItem {
	since := now.Add(-time.Duration(b.cfg.Needs.TaintDays) * 24 * time.Hour).UnixMilli()
	n, err := b.deps.Index.SessionTainted(ctx, since)
	if err != nil || n == 0 {
		return nil
	}
	return []uiapi.NeedItem{{
		ID: "taint:" + itoa(n), Kind: "taint", Severity: "warn", Title: "Sessions saw untrusted content", Detail: itoa(n) + " sessions in the last " + itoa(b.cfg.Needs.TaintDays) + " days",
		Created: now.UTC().Format(time.RFC3339), Ref: uiapi.NeedRef{Type: "sessions", ID: ""}, Actions: []string{"open", "later"}, Evidence: []uiapi.EvidenceRow{{Label: "Sessions", Value: itoa(n)}},
	}}
}

// Later puts an item off for some hours.
func (b *Backend) Later(ctx context.Context, id string, hours int) (uiapi.NeedsYou, error) {
	if hours < 1 {
		hours = b.cfg.Needs.DefaultSnoozeHours
	}
	st := b.readNeeds()
	st.Snoozed[id] = b.deps.Now().Add(time.Duration(hours) * time.Hour).UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(st)
	if err := b.deps.Files.WriteFile(b.needsPath(), raw, b.cfg.PolicyFileMode); err != nil {
		return uiapi.NeedsYou{}, uiapi.Fail(uiapi.CodeUnavailable, "the state file could not be written")
	}
	return b.NeedsYou(ctx)
}

// ReleasePreview counts the asks of the last 7 days that a release would lower.
func (b *Backend) ReleasePreview(ctx context.Context, in uiapi.CreateRelease) (uiapi.ReleasePreview, error) {
	const days = 7
	out := uiapi.ReleasePreview{SinceDays: days, Examples: []uiapi.Event{}}
	since := b.deps.Now().Add(-days * 24 * time.Hour).UnixMilli()
	asks, _, err := b.deps.Index.AsksSince(ctx, since, b.deps.LogCfg.TailMaxLines)
	if err != nil {
		return out, b.wrap(err)
	}
	all, _ := b.deps.Index.Overview(ctx, days, b.deps.Now())
	out.Calls = all.Totals.Calls
	for _, e := range asks {
		if (in.Dir != "" && hasDirPrefix(e.Project, in.Dir)) || (in.Session != "" && e.Session == in.Session) {
			out.WouldLower++
			if len(out.Examples) < b.cfg.Run.ExamplesMax {
				out.Examples = append(out.Examples, e)
			}
		}
	}

	return out, nil
}

func hasDirPrefix(project, dir string) bool {
	return project == dir || (len(project) > len(dir) && project[:len(dir)] == dir && project[len(dir)] == filepath.Separator)
}

// LearnReplay counts the past asks of a suggestion's shape that accepting it would have lowered.
func (b *Backend) LearnReplay(ctx context.Context, id string) (uiapi.LearnReplay, error) {
	ev, err := b.LearnEvidence(ctx, id)
	if err != nil {
		return uiapi.LearnReplay{}, err
	}
	out := uiapi.LearnReplay{SinceDays: ev.Suggestion.WhySuggested.WindowDays, Calls: ev.Suggestion.Runs, WouldLower: ev.Suggestion.Runs, Examples: ev.Events}
	return out, nil
}
