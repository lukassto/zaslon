package cli

import (
	"context"
	"io"
	"sort"
	"strconv"

	"github.com/lukassto/zaslon/internal/secrets"
)

// redactCmd is `zaslon redact [--report]`: stdin to stdout through
// secrets.Redact. The report lists rule ids and counts on stderr, never text.
type redactCmd struct{ shared }

func (c redactCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("redact")
	report := fs.Bool("report", false, "")
	if done, code := c.parse(fs, args, "cli.usage.redact"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.redact", "")
	}
	data, err := io.ReadAll(c.In)
	if err != nil {
		return c.usageError("cli.usage.redact", c.Msg.Text("cli.read_stdin", "error", err.Error()))
	}
	out, findings := secrets.Redact(string(data))
	if _, err := io.WriteString(c.Out, out); err != nil {
		return c.fail(err)
	}
	if *report {
		counts := map[string]int{}
		for _, f := range findings {
			counts[f.Rule]++
		}
		ids := make([]string, 0, len(counts))
		for id := range counts {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			c.printf(c.Err, "cli.redact.report_line", "rule", id, "count", strconv.Itoa(counts[id]))
		}
	}
	return ExitOK
}
