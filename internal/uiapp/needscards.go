package uiapp

import (
	"context"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

// Severities of a card, from the least to the most urgent.
const (
	sevInfo     = "info"
	sevWarn     = "warn"
	sevCritical = "critical"
)

// row is one labelled fact of a card. The label is the key suffix of the
// catalogue entry ui.need.label.<label>.
func (b *Backend) rows(kv ...string) []uiapi.EvidenceRow {
	out := []uiapi.EvidenceRow{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			out = append(out, uiapi.EvidenceRow{Label: kv[i], Value: kv[i+1]})
		}
	}
	return out
}

func (b *Backend) learnCards(ctx context.Context, now time.Time) []uiapi.NeedItem {
	msg := b.msgFor(ctx)
	l, err := b.Learn(ctx)
	if err != nil {
		return nil
	}
	var out []uiapi.NeedItem
	for _, s := range l.Suggestions {
		if s.Classify != "" {
			out = append(out, b.classCard(msg, s, now))
			continue
		}
		days := itoa(s.SuggestedLifetimeSeconds / 86400)
		project := s.Project
		if project == "" {
			project = msg.Text("ui.need.value.all_projects")
		}
		out = append(out, uiapi.NeedItem{
			ID: "learn:" + s.ID, Kind: "learn_suggestion", Severity: sevInfo, Project: s.Project, Created: s.LastSeen,
			Title:  msg.Text("ui.need.learn.title", "shape", s.Shape, "runs", itoa(s.Runs)),
			Detail: s.Reason, Ref: uiapi.NeedRef{Type: "suggestion", ID: s.ID}, Actions: []string{"approve", "dismiss", "later"},
			Evidence: b.rows(
				msg.Text("ui.need.label.allowed"), msg.Text("ui.need.value.times_days", "runs", itoa(s.Runs), "days", itoa(s.DistinctDays)),
				msg.Text("ui.need.label.project"), project, msg.Text("ui.need.label.rule"), s.Rule,
				msg.Text("ui.need.label.last_seen"), agoText(msg, parseTime(s.LastSeen), now), msg.Text("ui.need.label.why"), s.WhySuggested.Text),
			Sample: s.Shape, Rule: s.Rule,
			Approve: msg.Text("ui.need.learn.approve", "days", days), Dismiss: msg.Text("ui.need.learn.dismiss"), Loosens: msg.Text("ui.need.learn.loosens"),
		})
	}
	return out
}

// classCard is the card of a suggestion to classify an unlisted tool. The
// shape starts with the tool name, the classification names the class.
func (b *Backend) classCard(msg messages.Messages, s uiapi.Suggestion, now time.Time) uiapi.NeedItem {
	tool, _, _ := strings.Cut(s.Shape, " ")
	standIn := b.classes[s.Classify].StandIn
	var field string
	switch s.Classify {
	case "cmd":
		field = msg.Text("ui.need.class.field_cmd")
	case "path":
		field = msg.Text("ui.need.class.field_path")
	case "url":
		field = msg.Text("ui.need.class.field_url")
	default:
		field = msg.Text("ui.need.class.field_none")
	}
	project := s.Project
	if project == "" {
		project = msg.Text("ui.need.value.all_projects")
	}
	return uiapi.NeedItem{
		ID: "learn:" + s.ID, Kind: "tool_classification", Severity: sevInfo, Project: s.Project, Created: s.LastSeen,
		Title:  msg.Text("ui.need.class.title", "tool", tool, "runs", itoa(s.Runs), "field", field),
		Detail: s.Reason, Ref: uiapi.NeedRef{Type: "suggestion", ID: s.ID}, Actions: []string{"approve", "dismiss", "later"},
		Evidence: b.rows(
			msg.Text("ui.need.label.allowed"), msg.Text("ui.need.value.times_days", "runs", itoa(s.Runs), "days", itoa(s.DistinctDays)),
			msg.Text("ui.need.label.class"), msg.Text("ui.need.value.class_like", "class", s.Classify, "stand_in", standIn),
			msg.Text("ui.need.label.project"), project, msg.Text("ui.need.label.sample"), s.Shape,
			msg.Text("ui.need.label.last_seen"), agoText(msg, parseTime(s.LastSeen), now), msg.Text("ui.need.label.question"), msg.Text("ui.need.value.question", "stand_in", standIn)),
		Sample: s.Shape, Rule: s.Rule,
		Approve: msg.Text("ui.need.class.approve", "tool", tool, "stand_in", standIn), Dismiss: msg.Text("ui.need.class.dismiss"),
		Loosens: msg.Text("ui.need.class.loosens", "tool", tool, "stand_in", standIn),
	}
}

// approvalCards are the releases that end soon and the approvals that the
// probation suspended.
func (b *Backend) approvalCards(ctx context.Context, now time.Time) []uiapi.NeedItem {
	msg := b.msgFor(ctx)
	list, err := b.deps.Approvals.List()
	if err != nil {
		return nil
	}
	uses, _ := b.deps.Index.ApprovalUses(ctx)
	var out, ending []uiapi.NeedItem
	limit := int((time.Duration(b.cfg.Needs.ExpiringHours) * time.Hour).Seconds())
	for _, a := range list {
		it := b.itemOf(a)
		switch {
		case a.Suspended != nil && a.Active(now):
			out = append(out, b.probationCard(msg, a, it, uses[a.ID], now))
		case a.Kind == approval.KindRelease && it.InForce && it.SecondsLeft <= limit:
			ending = append(ending, b.expiringCard(msg, it, uses[a.ID], now))
		}
	}
	// A suspension is news, a release that ends soon is a reminder: it goes first.
	return append(out, ending...)
}

func (b *Backend) probationCard(msg messages.Messages, a approval.Approval, it uiapi.ApprovalItem, use uidata.ApprovalUse, now time.Time) uiapi.NeedItem {
	signal := strings.TrimSuffix(signalText(msg, a.Suspended.Signal), ".")
	scope := it.Shape
	if scope == "" {
		scope = it.Scope.Value
	}
	return uiapi.NeedItem{
		ID: "probation:" + a.ID, Kind: "probation_result", Severity: sevWarn, Project: it.Project, Created: a.Suspended.At,
		Title:  msg.Text("ui.need.probation.title", "id", a.ID),
		Detail: signal, Ref: uiapi.NeedRef{Type: "approval", ID: a.ID}, Actions: []string{"open", "dismiss", "later"},
		Evidence: b.rows(
			msg.Text("ui.need.label.scope"), scope, msg.Text("ui.need.label.project"), it.Project,
			msg.Text("ui.need.label.ran"), msg.Text("ui.need.value.ran", "calls", itoa(use.Lowered)),
			msg.Text("ui.need.label.saw"), signal, msg.Text("ui.need.label.created"), agoText(msg, parseTime(a.Created), now)),
		Sample: it.Shape, Rule: a.Scope.Value, Dismiss: msg.Text("ui.need.probation.dismiss"),
	}
}

func (b *Backend) expiringCard(msg messages.Messages, it uiapi.ApprovalItem, use uidata.ApprovalUse, now time.Time) uiapi.NeedItem {
	what := it.Shape
	if r := it.Release; r != nil {
		what = "directory " + r.Dir
		if r.Scope == "session" {
			what = "session " + shortID(r.Session)
		}
	}
	return uiapi.NeedItem{
		ID: "release:" + it.ID, Kind: "release_expiring", Severity: sevInfo, Project: it.Project, Created: now.UTC().Format(time.RFC3339),
		Title:  msg.Text("ui.need.expiring.title", "what", what, "left", leftText(msg, it.SecondsLeft)),
		Detail: what, Ref: uiapi.NeedRef{Type: "approval", ID: it.ID}, Actions: []string{"open", "dismiss", "later"},
		Evidence: b.rows(
			msg.Text("ui.need.label.id"), it.ID, msg.Text("ui.need.label.scope"), what,
			msg.Text("ui.need.label.lowered"), msg.Text("ui.need.value.calls", "calls", itoa(use.Lowered)),
			msg.Text("ui.need.label.ends"), parseTime(it.Expires).Local().Format("15:04")),
		Sample: what, Dismiss: msg.Text("ui.need.expiring.dismiss"),
	}
}

// shortID is the first characters of a hashed session id, as the pages show it.
func shortID(id string) string {
	const n = 6
	if len(id) > n {
		return id[:n]
	}
	return id
}

func (b *Backend) taintCards(ctx context.Context, now time.Time) []uiapi.NeedItem {
	msg := b.msgFor(ctx)
	since := now.Add(-time.Duration(b.cfg.Needs.TaintDays) * 24 * time.Hour).UnixMilli()
	list, err := b.deps.Index.TaintedSessions(ctx, since, b.cfg.Needs.TaintMax)
	if err != nil {
		return nil
	}
	var out []uiapi.NeedItem
	active := b.activeTaint()
	for _, s := range list {
		// A released session is no longer waiting, although the log still says it was tainted.
		if _, ok := entryFor(active, s.ID); b.deps.Taint != nil && !ok {
			continue
		}
		last := time.UnixMilli(s.LastMs)
		out = append(out, uiapi.NeedItem{
			ID: "taint:" + s.ID, Kind: "taint", Severity: sevWarn, Project: s.Project, Created: last.UTC().Format(time.RFC3339),
			Title:  msg.Text("ui.need.taint.title", "session", shortID(s.ID)),
			Detail: msg.Text("ui.need.value.effect"), Ref: uiapi.NeedRef{Type: "session", ID: s.ID}, Actions: []string{"open", "dismiss", "later"},
			Evidence: b.rows(
				msg.Text("ui.need.label.directory"), s.Project, msg.Text("ui.need.label.calls"), msg.Text("ui.need.value.calls", "calls", itoa(s.Calls)),
				msg.Text("ui.need.label.last_call"), agoText(msg, last, now), msg.Text("ui.need.label.effect"), msg.Text("ui.need.value.effect")),
			Sample: "session " + shortID(s.ID), Dismiss: msg.Text("ui.need.taint.dismiss"),
		})
	}
	return out
}

func (b *Backend) healthCards(ctx context.Context, now time.Time) []uiapi.NeedItem {
	msg := b.msgFor(ctx)
	checks, err := b.checks(ctx)
	if err != nil {
		return nil
	}
	var out []uiapi.NeedItem
	for _, c := range checks {
		if c.Status == "ok" {
			continue
		}
		sev := sevInfo
		if c.Status != "warn" {
			sev = sevCritical
		}
		out = append(out, uiapi.NeedItem{
			ID: "health:" + c.ID, Kind: "health", Severity: sev, Created: now.UTC().Format(time.RFC3339),
			Title:  msg.Text("ui.need.health.title", "check", c.ID, "detail", cut(c.Message, b.cfg.Needs.TitleMax)),
			Detail: c.Message, Ref: uiapi.NeedRef{Type: "check", ID: c.ID}, Actions: []string{"open", "dismiss", "later"},
			Evidence: b.rows(msg.Text("ui.need.label.check"), c.ID, msg.Text("ui.need.label.status"), c.Status, msg.Text("ui.need.label.detail"), c.Message, msg.Text("ui.need.label.fix"), c.FixNote),
			Sample:   c.ID, Dismiss: msg.Text("ui.need.health.dismiss"),
		})
	}
	return out
}

// cut shortens text to n runes with an ellipsis of three dots.
func cut(text string, n int) string {
	r := []rune(text)
	if len(r) <= n {
		return text
	}
	return string(r[:n-3]) + "..."
}

// signalText is the sentence for a drift signal of the probation.
func signalText(msg messages.Messages, signal string) string {
	return msg.Text("app.probation.signal." + signal)
}
