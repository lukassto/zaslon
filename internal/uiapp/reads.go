package uiapp

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

func (b *Backend) wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, uidata.ErrNotFound):
		return uiapi.Fail(uiapi.CodeNotFound, "not found")
	case errors.Is(err, uidata.ErrRefused):
		return uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return uiapi.Fail(uiapi.CodeTimeout, "the query took too long")
	}
	var api *uiapi.Error
	if errors.As(err, &api) {
		return err
	}
	b.logf("read_failed", "error_class", "index")
	return uiapi.Fail(uiapi.CodeInternal, "the index could not answer")
}

// Overview answers the first page.
func (b *Backend) Overview(ctx context.Context, days int) (uiapi.Overview, error) {
	o, err := b.deps.Index.Overview(ctx, days, b.deps.Now())
	o.Index = b.indexStatus()
	o.Chain = uiapi.ChainState{OK: o.Index.ChainOK, Entries: o.Index.Entries}
	return o, b.wrap(err)
}

// Activity lists events with facets.
func (b *Backend) Activity(ctx context.Context, q uiapi.Query) (uiapi.ActivityList, error) {
	f, err := filterOf(q)
	if err != nil {
		return uiapi.ActivityList{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	limit, _ := strconv.Atoi(q["limit"])
	out, err := b.deps.Index.Activity(ctx, f, limit)
	out.Index = b.indexStatus()
	return out, b.wrap(err)
}

func filterOf(q uiapi.Query) (uidata.Filter, error) {
	f := uidata.Filter{Verdict: q["verdict"], Tool: q["tool"], Rule: q["rule"], Project: q["project"], Session: q["session"], Event: q["event"], DecidedBy: q["decided_by"], Host: q["agent"], ConfirmedBy: q["confirmed_by"], Text: q["q"]}
	var err error
	if f.Before, err = uidata.DecodeCursor(q["cursor"]); err != nil {
		return f, err
	}
	for _, p := range []struct {
		raw string
		dst *time.Time
	}{{q["since"], &f.Since}, {q["until"], &f.Until}} {
		if p.raw == "" {
			continue
		}
		if *p.dst, err = time.Parse(time.RFC3339, p.raw); err != nil {
			return f, errors.New("since and until are RFC 3339 times")
		}
	}
	return f, nil
}

// EventDetail explains one event.
func (b *Backend) EventDetail(ctx context.Context, id string) (uiapi.EventDetail, error) {
	e, err := b.deps.Index.Event(ctx, id)
	if err != nil {
		return uiapi.EventDetail{}, b.wrap(err)
	}
	rel, err := b.deps.Index.Related(ctx, e.ToolUse, 20)
	if err != nil {
		return uiapi.EventDetail{}, b.wrap(err)
	}
	msg := b.msgFor(ctx)
	ex := uiapi.Explain{Rule: e.Rule, Reason: e.Reason, Related: rel, RuleSummary: ruleSummary(msg, e.Rule), ReasonText: reasonText(msg, e.Reason)}
	if e.Verdict == uiapi.VerdictAsk {
		ran := false
		for _, r := range rel {
			ran = ran || r.Event == "post"
		}
		ex.RanAfterAsk = &ran
	}
	ex.Approval = b.approvalByID(ctx, e.Approval)
	return uiapi.EventDetail{Event: e, Explain: ex}, nil
}

// ruleSummary names the pack of a rule id, which is what the id itself says.
func ruleSummary(msg messages.Messages, rule string) string {
	for i := 0; i < len(rule); i++ {
		if rule[i] == '.' {
			return msg.Text("ui.rule.pack", "pack", rule[:i])
		}
	}
	return ""
}

// reasonText turns a stable reason code into words. A code it does not know is
// shown as it is, never guessed.
func reasonText(msg messages.Messages, code string) string {
	switch {
	case code == "":
		return ""
	case len(code) > 8 && code[:8] == "release.":
		return msg.Text("ui.reason.release", "code", code)
	}
	return code
}

// Sessions lists sessions.
func (b *Backend) Sessions(ctx context.Context, q uiapi.Query) (uiapi.SessionList, error) {
	before, err := uidata.DecodeCursor(q["cursor"])
	if err != nil {
		return uiapi.SessionList{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	limit, _ := strconv.Atoi(q["limit"])
	out, err := b.deps.Index.Sessions(ctx, q["project"], before, limit)
	return out, b.wrap(err)
}

// SessionDetail shows one session.
func (b *Backend) SessionDetail(ctx context.Context, id string) (uiapi.SessionDetail, error) {
	out, err := b.deps.Index.Session(ctx, id)
	return out, b.wrap(err)
}

// QueryViews lists the views of the Query page.
func (b *Backend) QueryViews(ctx context.Context) (uiapi.QueryViews, error) {
	out, err := b.deps.Index.Views(ctx)
	return out, b.wrap(err)
}

// Query runs one read-only statement.
func (b *Backend) Query(ctx context.Context, in uiapi.QueryRequest) (uiapi.QueryResult, error) {
	out, err := b.deps.Index.Query(ctx, in.SQL, in.Limit)
	return out, b.wrap(err)
}
