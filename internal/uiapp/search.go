package uiapp

import (
	"context"
	"io"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Search looks through rules, shapes, reasons and sessions of the index and
// names each rule the way the rule list does.
func (b *Backend) Search(ctx context.Context, q string) (uiapi.SearchResults, error) {
	out, err := b.deps.Index.Search(ctx, q)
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

// Export writes the filtered range as JSON lines.
func (b *Backend) Export(ctx context.Context, w io.Writer, q uiapi.Query) error {
	f, err := filterOf(q)
	if err != nil {
		return uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	return b.wrap(b.deps.Index.Export(ctx, f, w))
}
