package uiapp

import (
	"context"
	"io"
	"strconv"

	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

// Search looks through rules, shapes, reasons and sessions of the index, and
// names each rule the way the rule list does. The groups come one page at a
// time: group picks rule or session, cursor and limit page through them.
func (b *Backend) Search(ctx context.Context, q uiapi.Query) (uiapi.SearchResults, error) {
	before, err := uidata.DecodeCursor(q["cursor"])
	if err != nil {
		return uiapi.SearchResults{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	if g := q["group"]; g != "" && g != uidata.GroupRule && g != uidata.GroupSession {
		return uiapi.SearchResults{}, uiapi.Fail(uiapi.CodeBadRequest, "group is rule or session")
	}
	limit, _ := strconv.Atoi(q["limit"])
	out, err := b.deps.Index.Search(ctx, q["q"], uidata.SearchPage{Group: q["group"], Before: before, Limit: limit})
	if err != nil {
		return out, b.wrap(err)
	}
	if list, lerr := b.Rules(ctx); lerr == nil {
		info := map[string]uiapi.RuleInfo{}
		for _, r := range list.Rules {
			info[r.ID] = r
		}
		for i, r := range out.Rules {
			out.Rules[i].Summary = info[r.ID].Summary
		}
	}
	return out, nil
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
