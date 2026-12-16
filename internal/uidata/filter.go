package uidata

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// EventAll as Filter.Event lists every kind of entry, not only the calls.
const EventAll = "*"

// Filter selects events. Empty members select everything.
type Filter struct {
	Verdict, Tool, Rule, Project, Session, Event, Shape, DecidedBy, Host, ConfirmedBy, Text string
	// AnyText selects the calls that match at least one of these words, where
	// Text selects the calls that match all of its words.
	AnyText      []string
	Since, Until time.Time
	// Before is the cursor: only events with a smaller sequence number.
	Before int
}

// where builds the condition and its arguments. Values are always bound, never
// part of the statement.
func (f Filter) where(cfg Config, skip string) (string, []any) {
	var conds []string
	var args []any
	add := func(col, v string) {
		if v == "" || col == skip {
			return
		}
		vals := strings.Split(v, ",")
		if col == "project" {
			vals = projectValues(v)
		}
		marks := strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",")
		conds = append(conds, exprOf(col)+" IN ("+marks+")")
		for _, x := range vals {
			args = append(args, x)
		}
	}
	add("decided_by", f.DecidedBy)
	add("verdict", f.Verdict)
	add("tool", f.Tool)
	add("rule", f.Rule)
	add("project", f.Project)
	add("session", f.Session)
	add("host", f.Host)
	add("confirmed_by", f.ConfirmedBy)
	add("shape", f.Shape)
	switch f.Event {
	case EventAll:
	case "":
		if skip != "event" {
			conds = append(conds, "event = 'pre'")
		}
	default:
		add("event", f.Event)
	}
	rc, ra := f.rangeConds()
	conds, args = append(conds, rc...), append(args, ra...)
	tc, ta := f.textConds(cfg)
	conds, args = append(conds, tc...), append(args, ta...)
	if len(conds) == 0 {
		return "1 = 1", nil
	}
	return strings.Join(conds, " AND "), args
}

// textConds are the full-text conditions: one for the words that must all
// match and one for the words of which one must match.
func (f Filter) textConds(cfg Config) (conds []string, args []any) {
	for _, match := range []string{ftsQuery(cfg, f.Text), ftsAny(cfg, f.AnyText)} {
		if match != "" {
			conds, args = append(conds, "seq IN (SELECT rowid FROM events_fts WHERE events_fts MATCH ?)"), append(args, match)
		}
	}
	return conds, args
}

// rangeConds are the conditions on time and on the page cursor.
func (f Filter) rangeConds() (conds []string, args []any) {
	if !f.Since.IsZero() {
		conds, args = append(conds, "t_ms >= ?"), append(args, f.Since.UnixMilli())
	}
	if !f.Until.IsZero() {
		conds, args = append(conds, "t_ms < ?"), append(args, f.Until.UnixMilli())
	}
	if f.Before > 0 {
		conds, args = append(conds, "seq < ?"), append(args, f.Before)
	}
	return conds, args
}

// ftsQuery turns what a person typed into a safe FTS5 query: every word is a
// quoted prefix term, so no FTS operator, column filter or parenthesis typed
// into the box has a meaning.
func ftsQuery(cfg Config, text string) string {
	var terms []string
	for _, w := range strings.Fields(text) {
		if len(terms) >= cfg.Search.MaxTerms {
			break
		}
		if len(w) > cfg.Search.MaxTermBytes {
			w = w[:cfg.Search.MaxTermBytes]
		}
		terms = append(terms, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`)
	}
	return strings.Join(terms, " ")
}

// EncodeCursor and DecodeCursor keep the cursor opaque to the page.
func EncodeCursor(seq int) string { return strconv.Itoa(seq) }

// DecodeCursor reads a cursor. An empty cursor is the first page.
func DecodeCursor(c string) (int, error) {
	if c == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(c)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("uidata: bad cursor %q", c)
	}
	return n, nil
}

func eventOf(scan func(...any) error) (uiapi.Event, error) {
	var e uiapi.Event
	var seq, mon, taint int
	err := scan(&seq, &e.Time, &e.Session, &e.Event, &e.Tool, &e.Verdict, &e.Rule, &mon, &e.Reason, &e.InputSHA256, &e.Preview,
		&e.Shape, &e.Host, &e.Project, &taint, &e.Approval, &e.ConfirmedBy, &e.ToolUse, &e.DecidedBy, &e.Outcome)
	e.ID, e.Monitored, e.Tainted = strconv.Itoa(seq), mon == 1, taint == 1
	return e, err
}

// ranExpr is true for an ask that a later post entry with the same tool use
// shows as run. The audit entry has no field for the answer of the person.
const ranExpr = `(tool_use <> '' AND EXISTS (SELECT 1 FROM events p WHERE p.tool_use = events.tool_use AND p.event = 'post'))`

// The audit log keeps these literals of the guard commands: the reason of the
// entry that creates a learned approval or a tool classification (see
// internal/cli, learnui.go and learnclass.go), and the rule that asks about a
// tool nobody classified (internal/toolclass).
const (
	// LearnedReason and ToolClassReason are the reasons of the entry that creates a learned approval or a classification.
	LearnedReason   = "learned"
	ToolClassReason = "tool-class"
	unknownToolRule = "zaslon.unknown-tool"
)

// createdBy is the reason of the entry that created the approval of the row.
const createdBy = `(SELECT c.reason FROM events c WHERE c.approval = events.approval AND c.event = 'learn_apply' LIMIT 1)`

// classifiedTools are the tools that a person classified, from the entries
// that created the classifications. Their shape starts with the tool name.
const classifiedTools = `(SELECT substr(shape, 1, instr(shape || ' ', ' ') - 1) FROM events WHERE event = 'learn_apply' AND reason = '` + ToolClassReason + `')`

// outcomeExpr and decidedExpr derive what the sealed audit entry does not
// hold. They read only fields that exist; see docs/reference/dashboard-api.md.
// An entry that monitor mode only observed was decided by monitor mode, a call
// of a classified tool by its class, and an approval is told apart by the
// reason of the entry that created it.
const (
	outcomeExpr = `(CASE WHEN event <> 'pre' THEN '' WHEN verdict = 'deny' THEN 'stopped' WHEN verdict = 'ask' THEN (CASE WHEN ` + ranExpr + ` THEN 'ran' ELSE 'stopped' END) WHEN verdict = 'allow' THEN 'ran' ELSE '' END)`
	decidedExpr = `(CASE WHEN confirmed_by IN ('ui', 'cli') THEN confirmed_by WHEN event <> 'pre' THEN '' WHEN monitored = 1 THEN 'monitor'` +
		` WHEN approval <> '' AND reason LIKE 'release.%' THEN 'release'` +
		` WHEN approval <> '' THEN (CASE ` + createdBy + ` WHEN '` + LearnedReason + `' THEN 'learned' ELSE 'approval' END)` +
		` WHEN tool IN ` + classifiedTools + ` AND rule <> '` + unknownToolRule + `' THEN 'tool_class'` +
		` WHEN verdict = 'ask' THEN (CASE WHEN ` + ranExpr + ` THEN 'human_yes' ELSE 'human_no' END) ELSE 'rule' END)`
)

// confirmedExpr is how an entry was confirmed: `ui` or `cli` when the entry says
// so and `none` otherwise, so the facet counts every entry like the page shows.
const confirmedExpr = `(CASE WHEN confirmed_by IN ('ui', 'cli') THEN confirmed_by ELSE 'none' END)`

// exprOf maps a filter name to its column or derived expression.
func exprOf(col string) string {
	switch col {
	case "decided_by":
		return decidedExpr
	case "outcome":
		return outcomeExpr
	case "confirmed_by":
		return confirmedExpr
	}
	return col
}

const eventColumns = `seq, ts, session, event, tool, verdict, rule, monitored, reason, input_sha256, preview, shape, host, project, tainted, approval, confirmed_by, tool_use, ` + decidedExpr + `, ` + outcomeExpr
