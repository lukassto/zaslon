package uidata

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Export formats.
const (
	FormatJSONL = "jsonl"
	FormatCSV   = "csv"
)

// ExportInfo says what an export holds before it is written, so a caller can
// state it in headers: Total rows match, Rows of them are written, and the
// rest is cut off at the configured cap.
type ExportInfo struct {
	Total, Rows int
	Truncated   bool
}

// csvHeader is the column order of a CSV export, the members of uiapi.Event
// in the order of csvRow.
func csvHeader() []string {
	return []string{"id", "time", "session", "event", "tool", "verdict", "rule", "monitored", "reason", "input_sha256", "preview", "shape", "host", "project", "tainted", "approval", "confirmed_by", "tool_use", "decided_by", "outcome"}
}

// ExportInfoOf counts the rows that an export of the filter would write.
func (s *Store) ExportInfoOf(ctx context.Context, f Filter) (ExportInfo, error) {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	var info ExportInfo
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM events WHERE `+cond, args...).Scan(&info.Total); err != nil {
		return info, fmt.Errorf("uidata: export count: %w", err)
	}
	info.Rows = min(info.Total, s.cfg.Export.MaxRows)
	info.Truncated = info.Total > info.Rows
	return info, nil
}

// Export writes the filtered events, newest first like the Activity list, so
// the cap cuts off the oldest ones. The index holds shapes and redacted
// previews only, so no secret text can be in it. The rows stream: nothing but
// one row is held in memory.
func (s *Store) Export(ctx context.Context, f Filter, format string, w io.Writer) error {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE `+cond+` ORDER BY seq DESC LIMIT ?`, append(args, s.cfg.Export.MaxRows)...) //nolint:gosec // G202: constants and bound placeholders
	if err != nil {
		return fmt.Errorf("uidata: export: %w", err)
	}
	defer func() { _ = rows.Close() }()
	put, flush, err := encoderOf(format, w)
	if err != nil {
		return err
	}
	for rows.Next() {
		e, err := eventOf(rows.Scan)
		if err != nil {
			return err
		}
		if err := put(e); err != nil {
			return wrap(err)
		}
	}
	if err := rows.Err(); err != nil {
		return wrap(err)
	}
	return wrap(flush())
}

// encoderOf returns the function that writes one event and the one that ends the file.
func encoderOf(format string, w io.Writer) (put func(uiapi.Event) error, flush func() error, err error) {
	switch format {
	case "", FormatJSONL:
		enc := json.NewEncoder(w)
		return func(e uiapi.Event) error { return enc.Encode(e) }, func() error { return nil }, nil
	case FormatCSV:
		cw := csv.NewWriter(w)
		if err := cw.Write(csvHeader()); err != nil {
			return nil, nil, wrap(err)
		}
		return func(e uiapi.Event) error { return cw.Write(csvRow(e)) }, func() error { cw.Flush(); return cw.Error() }, nil
	}
	return nil, nil, fmt.Errorf("uidata: unknown export format %q", format)
}

func csvRow(e uiapi.Event) []string {
	cells := []string{e.ID, e.Time, e.Session, e.Event, e.Tool, e.Verdict, e.Rule, strconv.FormatBool(e.Monitored), e.Reason, e.InputSHA256, e.Preview, e.Shape, e.Host, e.Project, strconv.FormatBool(e.Tainted), e.Approval, e.ConfirmedBy, e.ToolUse, e.DecidedBy, e.Outcome}
	for i, c := range cells {
		cells[i] = plainCell(c)
	}
	return cells
}

// plainCell keeps a spreadsheet from running a cell as a formula: a cell that
// starts with one of these characters gets a leading quote, which every
// spreadsheet shows as text.
func plainCell(c string) string {
	if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
		return "'" + c
	}
	return c
}
