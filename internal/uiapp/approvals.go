package uiapp

import (
	"context"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/uiapi"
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

// Approvals lists approvals, newest first. Expired ones only on request.
func (b *Backend) Approvals(_ context.Context, all bool) (uiapi.ApprovalList, error) {
	list, err := b.deps.Approvals.List()
	if err != nil {
		return uiapi.ApprovalList{}, uiapi.Fail(uiapi.CodeUnavailable, "the approvals file could not be read")
	}
	out := uiapi.ApprovalList{Items: []uiapi.ApprovalItem{}}
	now := b.deps.Now()
	for i := len(list) - 1; i >= 0; i-- {
		if all || list[i].Active(now) {
			out.Items = append(out.Items, b.itemOf(list[i]))
		}
	}
	return out, nil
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
