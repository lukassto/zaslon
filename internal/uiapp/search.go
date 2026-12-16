package uiapp

import (
	"context"
	"io"
	"strconv"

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
	}
	return kind, false
}

// Export prepares the download of every event that the filters select, in the
// format of the `format` parameter (JSON lines unless it says csv).
func (b *Backend) Export(ctx context.Context, q uiapi.Query) (uiapi.ExportJob, error) {
	format := q["format"]
	if format == "" {
		format = uidata.FormatJSONL
	}
	kind, ok := exportType(format)
	if !ok {
		return uiapi.ExportJob{}, uiapi.Fail(uiapi.CodeBadRequest, "format is jsonl or csv")
	}
	f, err := filterOf(q)
	if err != nil {
		return uiapi.ExportJob{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	info, err := b.deps.Index.ExportInfoOf(ctx, f)
	if err != nil {
		return uiapi.ExportJob{}, b.wrap(err)
	}
	return uiapi.ExportJob{
		ContentType: kind[0], Filename: "zaslon-activity." + kind[1], Total: info.Total, Rows: info.Rows, Truncated: info.Truncated,
		Write: func(ctx context.Context, w io.Writer) error { return b.wrap(b.deps.Index.Export(ctx, f, format, w)) },
	}, nil
}
