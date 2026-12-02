package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/lukassto/zaslon/internal/untrusted"
)

// Exit codes of scan-text.
const (
	exitScanLow  = 10
	exitScanHigh = 11
)

// scanTextCmd is `zaslon scan-text`. It reports kinds, lines and code points,
// never the text itself.
type scanTextCmd struct{ shared }

func (c scanTextCmd) Run(_ context.Context, args []string) int {
	fs := c.newFlags("scan-text")
	if done, code := c.parse(fs, args, "cli.usage.scan_text"); done {
		return code
	}
	if fs.NArg() > 0 {
		return c.usageError("cli.usage.scan_text", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.usageError("cli.usage.scan_text", c.errText(err))
	}
	data, err := io.ReadAll(io.LimitReader(c.In, int64(res.Config.Scan.MaxBytes)))
	if err != nil {
		return c.usageError("cli.usage.scan_text", c.Msg.Text("cli.read_stdin", "error", err.Error()))
	}
	findings := untrusted.Scan(string(data))
	for _, f := range findings {
		_, _ = fmt.Fprintln(c.Out, f)
	}
	switch untrusted.Highest(findings) {
	case untrusted.High:
		return exitScanHigh
	case untrusted.Low:
		return exitScanLow
	}
	return ExitOK
}
