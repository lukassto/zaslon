package view

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// Export formats.
const (
	FormatJSON = "json"
	FormatCSV  = "csv"
	FormatOTLP = "otlp-json"
)

// Export writes entries in the named format. The entries carry rule ids and
// hashes only, so nothing is left to redact.
func Export(w io.Writer, format string, entries []audit.Entry, cfg Config, layout string) error {
	switch format {
	case FormatJSON:
		if entries == nil {
			entries = []audit.Entry{}
		}
		return encode(w, entries)
	case FormatCSV:
		return writeCSV(w, entries, cfg)
	case FormatOTLP:
		return encode(w, otlp(entries, cfg, layout))
	}
	return fmt.Errorf("unknown export format %q", format)
}

func encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("write export: %w", err)
	}
	return nil
}

// columns returns the CSV columns of an entry by header name.
func columns(e audit.Entry) map[string]string {
	return map[string]string{
		"time": e.Time, "event": e.Event, "session": e.Session, "tool": e.Tool, "verdict": e.Verdict,
		"rule": e.Rule, "monitored": strconv.FormatBool(e.Monitored), "reason": e.Reason,
		"input_sha256": e.InputSHA256, "hash": e.Hash,
	}
}

func writeCSV(w io.Writer, entries []audit.Entry, cfg Config) error {
	cw := csv.NewWriter(w)
	_ = cw.Write(cfg.CSVHeader)
	for _, e := range entries {
		cols := columns(e)
		row := make([]string, len(cfg.CSVHeader))
		for i, col := range cfg.CSVHeader {
			row[i] = cols[col]
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}
	return nil
}

type attr struct {
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

func str(k, v string) attr { return attr{k, map[string]any{"stringValue": v}} }

// otlp builds an OTLP/JSON logs payload: one resource, one scope, one log
// record per entry.
func otlp(entries []audit.Entry, cfg Config, layout string) map[string]any {
	records := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		sev, ok := cfg.OTLP.Severity[e.Verdict]
		if !ok {
			sev = cfg.OTLP.Severity["other"]
		}
		attrs := []attr{str("zaslon.event", e.Event), str("zaslon.hash", e.Hash)}
		for _, a := range [][2]string{
			{"zaslon.tool", e.Tool},
			{"zaslon.verdict", e.Verdict},
			{"zaslon.rule", e.Rule},
			{"zaslon.session", e.Session},
			{"zaslon.reason", e.Reason},
			{"zaslon.input_sha256", e.InputSHA256},
		} {
			if a[1] != "" {
				attrs = append(attrs, str(a[0], a[1]))
			}
		}
		attrs = append(attrs, attr{"zaslon.monitored", map[string]any{"boolValue": e.Monitored}})
		var nanos int64
		if t, err := time.Parse(layout, e.Time); err == nil {
			nanos = t.UnixNano()
		}
		records = append(records, map[string]any{
			"timeUnixNano":   strconv.FormatInt(nanos, 10),
			"severityNumber": sev.Number,
			"severityText":   sev.Text,
			"body":           map[string]any{"stringValue": e.Event + " " + e.Verdict + " " + e.Rule},
			"attributes":     attrs,
		})
	}
	return map[string]any{"resourceLogs": []any{map[string]any{
		"resource":  map[string]any{"attributes": []attr{str("service.name", cfg.OTLP.Service)}},
		"scopeLogs": []any{map[string]any{"scope": map[string]any{"name": cfg.OTLP.Scope}, "logRecords": records}},
	}}}
}
