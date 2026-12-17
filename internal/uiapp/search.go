package uiapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"

	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/audit/bundle"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

// Search answers a question with one page of groups. The words are widened by
// the synonym table of the configuration. A rule group is a rule whose text
// holds a word, with the calls the rule decided, the best match first. A
// session group is a session with a call that matches any word. group picks
// rule (the default) or session, cursor and limit page through the groups.
func (b *Backend) Search(ctx context.Context, q uiapi.Query) (uiapi.SearchResults, error) {
	out := uiapi.SearchResults{Query: q["q"], Groups: []uiapi.SearchGroup{}}
	at, err := uidata.DecodeCursor(q["cursor"])
	if err != nil {
		return out, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	group := q["group"]
	if group != "" && group != uidata.GroupRule && group != uidata.GroupSession {
		return out, uiapi.Fail(uiapi.CodeBadRequest, "group is rule or session")
	}
	limit, _ := strconv.Atoi(q["limit"])
	words := expandTerms(searchTerms(q["q"], b.cfg.Search.MinTermBytes), b.cfg.Search.Synonyms)
	if len(words) == 0 {
		return out, nil
	}
	list, err := b.Rules(ctx)
	if err != nil {
		return out, err
	}
	ranked := rankRules(words, list.Rules)
	out.Rules = len(ranked)
	if group == uidata.GroupSession {
		return b.sessionGroups(ctx, out, words, q["project"], at, limit)
	}
	return b.ruleGroups(ctx, out, ranked, q["project"], at, b.deps.Index.PageLimit(limit))
}

// ruleGroups fills one page of the ranked rules. The cursor is the position in
// the ranking, which only changes when the rules do. A project narrows the
// calls of each group, not the rules: a rule with no call there stays, with a
// count of 0, so the ranking and its cursor do not depend on the project.
func (b *Backend) ruleGroups(ctx context.Context, out uiapi.SearchResults, ranked []rankedRule, project string, at, limit int) (uiapi.SearchResults, error) {
	out.TotalGroups = len(ranked)
	end := min(at+limit, len(ranked))
	if at >= len(ranked) {
		return out, nil
	}
	for _, m := range ranked[at:end] {
		n, items, err := b.deps.Index.RuleCalls(ctx, m.Rule.ID, project)
		if err != nil {
			return out, b.wrap(err)
		}
		g := uiapi.SearchGroup{
			Kind: uidata.GroupRule, Key: m.Rule.ID, Count: n, Items: items,
			Rule:    &uiapi.SearchRuleRef{ID: m.Rule.ID, Verdict: m.Rule.Verdict, Source: m.Rule.Source, Summary: m.Rule.Summary},
			Matched: []uiapi.SearchMatch{},
		}
		for _, w := range m.Matched[:min(len(m.Matched), b.cfg.Search.WhyTerms)] {
			g.Matched = append(g.Matched, uiapi.SearchMatch{Term: w.Term, Via: w.Via})
		}
		out.Groups = append(out.Groups, g)
	}
	if end < len(ranked) {
		out.NextCursor = uidata.EncodeCursor(end)
	}
	return out, nil
}

// sessionGroups fills one page of the sessions that have a matching call.
func (b *Backend) sessionGroups(ctx context.Context, out uiapi.SearchResults, words []searchWord, project string, before, limit int) (uiapi.SearchResults, error) {
	page, err := b.deps.Index.SessionGroups(ctx, termsOf(words), project, before, limit)
	if err != nil {
		return out, b.wrap(err)
	}
	for _, g := range page.Groups {
		row, err := b.deps.Index.SessionRow(ctx, g.Key)
		if err != nil {
			return out, b.wrap(err)
		}
		g.Session = &row
		out.Groups = append(out.Groups, g)
	}
	out.NextCursor, out.TotalGroups = page.Next, page.Total
	return out, nil
}

// SearchSynonyms returns the table that Search widens words with, so the
// command palette ranks with the same words.
func (b *Backend) SearchSynonyms(context.Context) (uiapi.SearchSynonyms, error) {
	return uiapi.SearchSynonyms{Synonyms: b.cfg.Search.Synonyms}, nil
}

// exportType maps an export format to its content type and file extension.
func exportType(format string) (kind [2]string, ok bool) {
	switch format {
	case uidata.FormatJSONL:
		return [2]string{"application/x-ndjson", "jsonl"}, true
	case uidata.FormatCSV:
		return [2]string{"text/csv; charset=utf-8", "csv"}, true
	case uidata.FormatBundle:
		return [2]string{"application/json", "json"}, true
	}
	return kind, false
}

// Export prepares the download of every event that the filters select, in the
// format of the `format` parameter (JSON lines unless it says csv or bundle).
func (b *Backend) Export(ctx context.Context, q uiapi.Query) (uiapi.ExportJob, error) {
	format := q["format"]
	if format == "" {
		format = uidata.FormatJSONL
	}
	kind, ok := exportType(format)
	if !ok {
		return uiapi.ExportJob{}, uiapi.Fail(uiapi.CodeBadRequest, "format is jsonl, csv or bundle")
	}
	f, err := filterOf(q)
	if err != nil {
		return uiapi.ExportJob{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	info, err := b.deps.Index.ExportInfoOf(ctx, f)
	if err != nil {
		return uiapi.ExportJob{}, b.wrap(err)
	}
	if format == uidata.FormatBundle {
		return b.bundleJob(ctx, f, info, kind)
	}
	return uiapi.ExportJob{
		ContentType: kind[0], Filename: "zaslon-activity." + kind[1], Total: info.Total, Rows: info.Rows, Truncated: info.Truncated,
		Write: func(ctx context.Context, w io.Writer) error { return b.wrap(b.deps.Index.Export(ctx, f, format, w)) },
	}, nil
}

// bundleJob builds the verified bundle up front: it has to read the whole
// chain to find the covering anchor, and every reason to refuse must be known
// before the first byte is written.
func (b *Backend) bundleJob(ctx context.Context, f uidata.Filter, info uidata.ExportInfo, kind [2]string) (uiapi.ExportJob, error) {
	anchors, err := b.loadAnchors()
	if err != nil {
		return uiapi.ExportJob{}, err
	}
	raw, err := b.deps.Index.ExportBundle(ctx, f, anchors, b.deps.Version)
	if err != nil {
		return uiapi.ExportJob{}, b.bundleError(err)
	}
	return uiapi.ExportJob{
		ContentType: kind[0], Filename: "zaslon-audit-bundle." + kind[1], Total: info.Total, Rows: info.Rows, Truncated: info.Truncated,
		Write: func(_ context.Context, w io.Writer) error { return b.wrap(writeAll(w, raw)) },
	}, nil
}

// loadAnchors reads the anchor store of the managed directory. The page words
// every refusal from its reason, so each one is a conflict that names it.
func (b *Backend) loadAnchors() ([]anchor.Anchor, error) {
	path := b.deps.Paths.AnchorFile
	if path == "" {
		return nil, bundleRefusal(uiapi.CodeConflict, reasonNoStore, "this platform has no managed directory for anchors")
	}
	raw, err := b.deps.Files.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		b.logf("export_failed", "error_class", "anchors")
		return nil, bundleRefusal(uiapi.CodeConflict, reasonAnchorsBad, "the anchor file cannot be read")
	}
	all, err := anchor.ParseAll(raw)
	if err != nil {
		return nil, bundleRefusal(uiapi.CodeConflict, reasonAnchorsBad, "the anchor file is damaged")
	}
	if len(all) == 0 {
		return nil, bundleRefusal(uiapi.CodeConflict, reasonNoAnchor, "no anchor exists yet, run zaslon audit anchor")
	}
	return all, nil
}

// The reasons of a refused bundle. The page words each in its own language,
// so they are part of the API, see docs/reference/dashboard-api.md.
const (
	reasonNoStore    = "no_store"
	reasonAnchorsBad = "anchors_unreadable"
	reasonNoAnchor   = "no_anchor"
	reasonUncovered  = "not_anchored_yet"
	reasonNoEntries  = "no_entries"
	reasonLogBroken  = "log_broken"
	reasonMismatch   = "anchor_mismatch"
	reasonBehind     = "index_behind"
	reasonTooLarge   = "too_large"
)

func bundleRefusal(code, reason, message string) *uiapi.Error {
	e := uiapi.Fail(code, message)
	e.Details = map[string]any{"reason": reason}
	return e
}

// bundleError maps a failure of the bundle export to a refusal that names its reason.
func (b *Backend) bundleError(err error) error {
	switch {
	case errors.Is(err, bundle.ErrNoEntries):
		return bundleRefusal(uiapi.CodeConflict, reasonNoEntries, "no entry matches the filters")
	case errors.Is(err, bundle.ErrNoAnchor):
		return bundleRefusal(uiapi.CodeConflict, reasonUncovered, "no anchor counts the newest selected entry yet, run zaslon audit anchor")
	case errors.Is(err, bundle.ErrMismatch):
		return bundleRefusal(uiapi.CodeConflict, reasonMismatch, "the audit log and the anchor disagree")
	case errors.Is(err, bundle.ErrTooLarge):
		return bundleRefusal(uiapi.CodeTooLarge, reasonTooLarge, "the excerpt is too large for one bundle")
	case errors.Is(err, uidata.ErrLogBroken):
		return bundleRefusal(uiapi.CodeConflict, reasonLogBroken, "the audit chain is broken")
	case errors.Is(err, uidata.ErrIndexBehind):
		return bundleRefusal(uiapi.CodeConflict, reasonBehind, "the index and the audit log differ, try again in a moment")
	}
	return b.wrap(err)
}

// writeAll writes raw and wraps a failure, so the error is not a bare I/O one.
func writeAll(w io.Writer, raw []byte) error {
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("write bundle: %w", err)
	}
	return nil
}
