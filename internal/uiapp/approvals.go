package uiapp

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

// itemOf maps a stored approval to the API type.
func (b *Backend) itemOf(a approval.Approval) uiapi.ApprovalItem {
	now := b.deps.Now()
	it := uiapi.ApprovalItem{
		ID: a.ID, Kind: "typed", Scope: uiapi.ScopeInfo{Kind: a.Scope.Kind, Value: a.Scope.Value}, Shape: a.Shape,
		Project: a.Project.Path, Created: a.Created, Expires: a.Expires, Active: a.Active(now), InForce: a.Active(now), Suggestion: a.Suggestion,
	}
	if it.Project == "" {
		it.Project = a.Project.Remote
	}
	if exp, ok := a.ExpiresAt(); ok && exp.After(now) {
		it.SecondsLeft = int(exp.Sub(now) / time.Second)
	}
	switch {
	case a.Kind == approval.KindRelease && a.Release != nil:
		it.Kind = "release"
		it.Release = &uiapi.ReleaseInfo{Scope: a.Release.Scope(), Dir: a.Release.Dir, Session: a.Release.Session, Subagents: a.Release.Subagents}
	case a.Kind == approval.KindLearned:
		it.Kind = "learned"
		if e := a.Evidence; e != nil {
			it.Evidence = &uiapi.EvidenceInfo{Runs: e.Runs, Days: e.Days, First: e.First, Last: e.Last}
		}
	}
	return it
}

// Approvals lists approvals, newest first. Expired ones only on request, with
// the history of the ones that ended.
func (b *Backend) Approvals(ctx context.Context, all bool) (uiapi.ApprovalList, error) {
	list, err := b.deps.Approvals.List()
	if err != nil {
		return uiapi.ApprovalList{}, uiapi.Fail(uiapi.CodeUnavailable, "the approvals file could not be read")
	}
	uses, err := b.deps.Index.ApprovalUses(ctx)
	if err != nil {
		return uiapi.ApprovalList{}, b.wrap(err)
	}
	out := uiapi.ApprovalList{Items: []uiapi.ApprovalItem{}, History: []uiapi.ApprovalHistoryItem{}}
	now := b.deps.Now()
	inFile := map[string]bool{}
	for i := len(list) - 1; i >= 0; i-- {
		a := list[i]
		inFile[a.ID] = true
		if !all && !a.Active(now) {
			continue
		}
		it := b.itemOf(a)
		it.Lowered, it.By = uses[a.ID].Lowered, uses[a.ID].By
		out.Items = append(out.Items, it)
		if all && !a.Active(now) {
			out.History = append(out.History, b.historyOf(it, "expired", it.Expires))
		}
	}
	if all {
		out.History = append(out.History, b.goneApprovals(uses, inFile, now)...)
		sort.SliceStable(out.History, func(i, j int) bool { return out.History[i].Ended > out.History[j].Ended })
		if len(out.History) > b.cfg.Approvals.HistoryMax {
			out.History = out.History[:b.cfg.Approvals.HistoryMax]
		}
	}
	return out, nil
}

func (b *Backend) historyOf(it uiapi.ApprovalItem, state, ended string) uiapi.ApprovalHistoryItem {
	title := it.Shape
	if r := it.Release; r != nil {
		title = "directory " + r.Dir
		if r.Scope == "session" {
			title = "session " + shortID(r.Session)
		}
	}
	return uiapi.ApprovalHistoryItem{ID: it.ID, Kind: it.Kind, Title: title, Project: it.Project, State: state, Lowered: it.Lowered, By: it.By, Created: it.Created, Ended: ended}
}

// goneApprovals are the approvals that the log mentions and the approvals file
// does not hold any more: revoked, or expired and pruned. A classification is
// not an approval and has no end.
func (b *Backend) goneApprovals(uses map[string]uidata.ApprovalUse, inFile map[string]bool, now time.Time) []uiapi.ApprovalHistoryItem {
	var out []uiapi.ApprovalHistoryItem
	for id, u := range uses {
		if !inFile[id] && u.Reason != uidata.ToolClassReason {
			out = append(out, goneOf(id, u, now))
		}
	}
	return out
}

// goneOf describes one approval that left the file.
func goneOf(id string, u uidata.ApprovalUse, now time.Time) uiapi.ApprovalHistoryItem {
	it := uiapi.ApprovalHistoryItem{ID: id, Kind: "typed", Title: u.Shape, Project: u.Project, Lowered: u.Lowered, By: u.By, State: "ended"}
	switch {
	case u.Event == "release_create":
		it.Kind, it.Title = "release", "directory "+u.Project
		if strings.HasPrefix(u.Reason, "release.session") {
			it.Title = "session " + shortID(u.Session)
		}
	case u.Reason == uidata.LearnedReason:
		it.Kind = "learned"
	}
	started := u.FirstMs
	if u.Created {
		started = u.CreatedMs
	}
	it.Created = time.UnixMilli(started).UTC().Format(time.RFC3339)
	it.Ended = time.UnixMilli(u.LastMs).UTC().Format(time.RFC3339)
	if exp := parseTime(u.Expires); !exp.IsZero() {
		it.Ended, it.State = exp.UTC().Format(time.RFC3339), "revoked"
		if !exp.After(now) {
			it.State = "expired"
		}
	}
	return it
}

// approvalByID returns the approval with the id, nil when there is none.
func (b *Backend) approvalByID(_ context.Context, id string) *uiapi.ApprovalItem {
	if id == "" {
		return nil
	}
	list, err := b.deps.Approvals.List()
	if err != nil {
		return nil
	}
	for _, a := range list {
		if a.ID == id {
			it := b.itemOf(a)
			return &it
		}
	}
	return nil
}
