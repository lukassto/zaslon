package uiapp

import (
	"context"
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

func (b *Backend) learnList(ctx context.Context) (learn.ListOut, error) {
	var out learn.ListOut
	res, err := b.run(ctx, Cmd{Args: []string{"learn", "--list", "--format", "json"}})
	if err != nil {
		return out, err
	}
	return out, decodeCLI(res, &out)
}

// suggestionOf maps a suggestion of the learn command. Its two sentences are
// worded again in the language of the request.
func (b *Backend) suggestionOf(msg messages.Messages, d learn.SuggestionDoc) uiapi.Suggestion {
	return uiapi.Suggestion{
		ID: d.ID, Rule: d.Rule, Pack: d.Pack, Shape: d.Shape, Tool: d.Tool, Project: d.Project, Runs: d.Runs, DistinctDays: d.DistinctDays,
		FirstSeen: d.FirstSeen, LastSeen: d.LastSeen, SuggestedLifetimeSeconds: d.LifetimeSeconds, Reason: b.reword(msg, d.Reason),
		WhySuggested: uiapi.WhySuggested{Text: b.reword(msg, d.WhySuggested.Text), MinRuns: d.WhySuggested.MinRuns, MinDistinctDays: d.WhySuggested.MinDays, WindowDays: d.WhySuggested.WindowDays},
		Classify:     d.Classify,
	}
}

// Learn is the learn page: what is suggested, what is hidden, what was accepted.
func (b *Backend) Learn(ctx context.Context) (uiapi.LearnState, error) {
	l, err := b.learnList(ctx)
	if err != nil {
		return uiapi.LearnState{}, err
	}
	msg := b.msgFor(ctx)
	out := uiapi.LearnState{Suggestions: []uiapi.Suggestion{}, Dismissed: []uiapi.Dismissed{}, Approvals: []uiapi.ApprovalItem{}, HeldBack: []uiapi.HeldBack{}}
	for _, s := range l.Suggestions {
		out.Suggestions = append(out.Suggestions, b.suggestionOf(msg, s))
	}
	for _, d := range l.Dismissed {
		out.Dismissed = append(out.Dismissed, uiapi.Dismissed{ID: d.ID, Rule: d.Rule, Shape: d.Shape, Project: d.Project, At: d.At, Until: d.Until, Active: d.Active})
	}
	list, err := b.Approvals(ctx, false)
	if err != nil {
		return out, err
	}
	for _, it := range list.Items {
		if it.Kind == "learned" {
			out.Approvals = append(out.Approvals, it)
		}
	}
	return out, nil
}

// LearnEvidence shows the runs behind one suggestion.
func (b *Backend) LearnEvidence(ctx context.Context, id string) (uiapi.LearnEvidence, error) {
	l, err := b.learnList(ctx)
	if err != nil {
		return uiapi.LearnEvidence{}, err
	}
	for _, d := range l.Suggestions {
		if d.ID == id {
			return b.evidenceOf(ctx, b.suggestionOf(b.msgFor(ctx), d))
		}
	}
	return uiapi.LearnEvidence{}, uiapi.Fail(uiapi.CodeNotFound, "no such suggestion")
}

func (b *Backend) evidenceOf(ctx context.Context, s uiapi.Suggestion) (uiapi.LearnEvidence, error) {
	out := uiapi.LearnEvidence{Suggestion: s}
	var err error
	if out.PerDay, err = b.deps.Index.EvidenceDays(ctx, s.Project, s.Shape); err != nil {
		return out, b.wrap(err)
	}
	evs, err := b.deps.Index.Activity(ctx, uidata.Filter{Project: s.Project, Shape: s.Shape}, b.cfg.Run.ExamplesMax)
	if err != nil {
		return out, b.wrap(err)
	}
	out.Events = evs.Items
	if list, err := b.Approvals(ctx, true); err == nil {
		for _, it := range list.Items {
			if it.Suggestion == s.ID {
				cp := it
				out.ApprovalAfter = &cp
			}
		}
	}
	return out, nil
}

// graceArgs always passes the grace descriptor, because a first change needs it
// to open a window. The descriptor holds the token of the session's window, or
// nothing when there is none or it ended.
func (b *Backend) graceArgs(who *uiapi.Actor, args []string) ([]string, *string) {
	token := ""
	if who != nil && who.Grace != nil {
		if t, exp := who.Grace.Get(); t != "" && b.deps.Now().Before(exp) {
			token = t
		}
	}
	return append(args, "--grace-fd", itoa(b.cfg.Run.GraceFD)), &token
}

// remember stores a new grace window that a command opened.
func remember(who *uiapi.Actor, g *learn.GraceDoc) *string {
	if g == nil || who == nil || who.Grace == nil {
		return nil
	}
	if exp, err := time.Parse(time.RFC3339, g.Expires); err == nil {
		who.Grace.Set(g.Token, exp)
	}
	return &g.Expires
}

// ApplyLearn accepts a suggestion through `zaslon learn --apply`.
func (b *Backend) ApplyLearn(ctx context.Context, who *uiapi.Actor, id string) (uiapi.ApprovalResult, error) {
	args, fd := b.graceArgs(who, []string{"learn", "--apply", id, "--ui-confirmed", "--format", "json"})
	res, err := b.run(ctx, Cmd{Args: args, Fd3: fd})
	if err != nil {
		return uiapi.ApprovalResult{}, err
	}
	var out learn.ApplyOut
	if err := decodeCLI(res, &out); err != nil {
		return uiapi.ApprovalResult{}, err
	}
	item := b.approvalByID(ctx, out.Approval.ID)
	if item == nil {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeInternal, "the approval was created but is not readable")
	}
	return uiapi.ApprovalResult{Approval: *item, GraceExpires: remember(who, out.Grace)}, nil
}

// Dismiss hides a suggestion for some days, for good with 0.
func (b *Backend) Dismiss(ctx context.Context, _ *uiapi.Actor, id string, days int) (uiapi.LearnState, error) {
	args := []string{"learn", "--dismiss", id, "--format", "json"}
	if days > 0 {
		args = append(args, "--for", itoa(days*24)+"h")
	}
	return b.learnChange(ctx, args)
}

// Undismiss shows a hidden suggestion again.
func (b *Backend) Undismiss(ctx context.Context, _ *uiapi.Actor, id string) (uiapi.LearnState, error) {
	return b.learnChange(ctx, []string{"learn", "--undismiss", id, "--format", "json"})
}

func (b *Backend) learnChange(ctx context.Context, args []string) (uiapi.LearnState, error) {
	res, err := b.run(ctx, Cmd{Args: args})
	if err != nil {
		return uiapi.LearnState{}, err
	}
	var doc map[string]any
	if err := decodeCLI(res, &doc); err != nil {
		return uiapi.LearnState{}, err
	}
	return b.Learn(ctx)
}

// CreateRelease makes a scoped release through `zaslon allow --dir|--session`.
func (b *Backend) CreateRelease(ctx context.Context, who *uiapi.Actor, in uiapi.CreateRelease) (uiapi.ApprovalResult, error) {
	if (in.Dir == "") == (in.Session == "") {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeBadRequest, "a release covers one directory or one session")
	}
	args := []string{"allow", "--ui-confirmed", "--for", itoa(in.ForSeconds) + "s"}
	if in.Dir != "" {
		args = append(args, "--dir", in.Dir)
	} else {
		args = append(args, "--session", in.Session)
	}
	if in.Subagents {
		args = append(args, "--subagents")
	}
	args, fd := b.graceArgs(who, args)
	res, err := b.run(ctx, Cmd{Args: args, Fd3: fd})
	if err != nil {
		return uiapi.ApprovalResult{}, err
	}
	var out struct {
		Release struct {
			ID string `json:"id"`
		} `json:"release"`
		Grace *learn.GraceDoc `json:"grace"`
	}
	if err := decodeCLI(res, &out); err != nil {
		return uiapi.ApprovalResult{}, err
	}
	item := b.approvalByID(ctx, out.Release.ID)
	if item == nil {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeInternal, "the release was created but is not readable")
	}
	return uiapi.ApprovalResult{Approval: *item, GraceExpires: remember(who, out.Grace)}, nil
}

// Revoke removes an approval or a release. Removing lowers no protection, so
// it needs no proof of presence, like `zaslon allow revoke`.
func (b *Backend) Revoke(_ context.Context, _ *uiapi.Actor, id string) (uiapi.Revoked, error) {
	if err := b.deps.Approvals.Revoke(id); err != nil {
		if errors.Is(err, approval.ErrNotFound) {
			return uiapi.Revoked{}, uiapi.Fail(uiapi.CodeNotFound, "no approval with that id")
		}
		return uiapi.Revoked{}, uiapi.Fail(uiapi.CodeUnavailable, "the approvals file could not be changed")
	}
	return uiapi.Revoked{Revoked: id}, nil
}
