package uiapp

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// activeTaint maps the audit session id (a leading part of the SHA-256 that
// names the taint file) to the taint entries that still hold a tainted state.
// The audit log keeps saying "tainted" after a release, because it records
// what happened, so only the store tells whether a release still has an effect.
func (b *Backend) activeTaint() []taint.Entry {
	if b.deps.Taint == nil {
		return nil
	}
	entries, err := b.deps.Taint.List()
	if err != nil {
		return nil
	}
	var out []taint.Entry
	for _, e := range entries {
		if e.Err != nil || e.State.Tainted {
			out = append(out, e)
		}
	}
	return out
}

func entryFor(entries []taint.Entry, session string) (taint.Entry, bool) {
	if session == "" {
		return taint.Entry{}, false
	}
	for _, e := range entries {
		if strings.HasPrefix(e.ID, session) {
			return e, true
		}
	}
	return taint.Entry{}, false
}

func sourcesOf(e taint.Entry) []uiapi.TaintSource {
	out := make([]uiapi.TaintSource, 0, len(e.State.Sources))
	for _, s := range e.State.Sources {
		out = append(out, uiapi.TaintSource{Kind: s.Kind, Ref: s.Ref})
	}
	return out
}

// TaintedSessions lists the sessions that wait for a release: tainted in the
// recent past and still holding a taint state.
func (b *Backend) TaintedSessions(ctx context.Context) (uiapi.TaintList, error) {
	out := uiapi.TaintList{Items: []uiapi.TaintedSession{}}
	entries := b.activeTaint()
	if len(entries) == 0 {
		return out, nil
	}
	since := b.deps.Now().Add(-time.Duration(b.cfg.Needs.TaintDays) * 24 * time.Hour).UnixMilli()
	list, err := b.deps.Index.TaintedSessions(ctx, since, b.cfg.Needs.MaxItems)
	if err != nil {
		return out, b.wrap(err)
	}
	for _, s := range list {
		e, ok := entryFor(entries, s.ID)
		if !ok {
			continue
		}
		out.Items = append(out.Items, uiapi.TaintedSession{
			ID: s.ID, Project: s.Project, Calls: s.Calls, Sources: sourcesOf(e),
			Last:    time.UnixMilli(s.LastMs).UTC().Format(time.RFC3339),
			TaintAt: time.UnixMilli(s.FirstTaintMs).UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

// ReleaseSession ends the taint of one session: the same removal as
// `zaslon taint clear --session`, through the same taint store code. There is
// no undo, since the state and the secret fingerprints are deleted.
func (b *Backend) ReleaseSession(ctx context.Context, who *uiapi.Actor, id string, in uiapi.ReleaseSession) (uiapi.ReleaseSessionResult, error) {
	if b.deps.Taint == nil {
		return uiapi.ReleaseSessionResult{}, uiapi.Fail(uiapi.CodeUnavailable, "the taint state is not available")
	}
	if in.Confirm != b.cfg.Release.ConfirmWord {
		return uiapi.ReleaseSessionResult{}, uiapi.Fail(uiapi.CodeBadRequest, "the confirmation word does not match")
	}
	if err := b.deps.Prover.Prove(ctx, who, "release the session "+shortID(id)); err != nil {
		return uiapi.ReleaseSessionResult{}, err
	}
	switch _, err := b.deps.Taint.Release(id); {
	case err == nil:
	case errors.Is(err, taint.ErrNoSession):
		return uiapi.ReleaseSessionResult{}, uiapi.Fail(uiapi.CodeNotFound, "this session has no taint state")
	case errors.Is(err, taint.ErrAmbiguousSession):
		return uiapi.ReleaseSessionResult{}, uiapi.Fail(uiapi.CodeConflict, "more than one session fits this id")
	default:
		b.logf("release_failed", "error_class", "taint")
		return uiapi.ReleaseSessionResult{}, uiapi.Fail(uiapi.CodeUnavailable, "the taint state could not be removed")
	}
	b.auditChange("session_release")
	return uiapi.ReleaseSessionResult{Released: id, GraceExpires: graceOf(who)}, nil
}
