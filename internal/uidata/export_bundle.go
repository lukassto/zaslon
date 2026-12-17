package uidata

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/audit/bundle"
)

// FormatBundle is the export format that carries a verified bundle, see
// package bundle. The other formats stream rows from the index, this one
// reads the audit log, because a bundle holds the entries as the log stores them.
const FormatBundle = "bundle"

// Errors of a bundle export beyond those of package bundle.
var (
	// ErrLogBroken means that the chain of the audit log does not verify, so a bundle would carry the damage.
	ErrLogBroken = errors.New("uidata: the audit chain is broken")
	// ErrIndexBehind means that the index selected entries the log does not hold, for example after a rotation or a replaced file.
	ErrIndexBehind = errors.New("uidata: the index and the audit log differ")
)

// exportHashes returns the hashes of the events an export of f selects, the
// newest ones up to the cap, like [Store.Export] does.
func (s *Store) exportHashes(ctx context.Context, f Filter) (map[string]bool, error) {
	f.Before = 0
	cond, args := f.where(s.cfg, "")
	rows, err := s.db.QueryContext(ctx, `SELECT hash FROM events WHERE `+cond+` ORDER BY seq DESC LIMIT ?`, append(args, s.cfg.Export.MaxRows)...) //nolint:gosec // G202: constants and bound placeholders
	if err != nil {
		return nil, fmt.Errorf("uidata: export hashes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]bool{}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, wrap(err)
		}
		out[h] = true
	}
	return out, wrap(rows.Err())
}

// ExportBundle returns the verified bundle of the events that f selects,
// vouched for by the covering anchor among anchors. It reads the audit log
// again, so the entries are the stored lines and not what the index kept.
func (s *Store) ExportBundle(ctx context.Context, f Filter, anchors []anchor.Anchor, zaslonVersion string) ([]byte, error) {
	cfg, err := bundle.DefaultConfig()
	if err != nil {
		return nil, wrap(err)
	}
	want, err := s.exportHashes(ctx, f)
	if err != nil {
		return nil, err
	}
	found := 0
	b := bundle.NewBuilder(cfg, anchors, func(e audit.Entry) bool {
		if want[e.Hash] {
			found++
		}
		return want[e.Hash]
	})
	rep, err := audit.Scan(s.auditPath, b.Visit)
	if err != nil {
		return nil, fmt.Errorf("uidata: read the audit log: %w", err)
	}
	if !rep.OK {
		return nil, ErrLogBroken
	}
	if found < len(want) {
		return nil, ErrIndexBehind
	}
	layout := time.RFC3339Nano
	doc, err := b.Finish(bundle.Meta{Now: s.now(), TimeLayout: layout, ZaslonVersion: zaslonVersion, Filter: bundleFilter(f, layout)})
	if err != nil {
		return nil, err
	}
	return bundle.Encode(doc)
}

// bundleFilter describes the filter for the manifest of a bundle. The words
// of a text search are not recorded: a person may have typed anything there.
func bundleFilter(f Filter, layout string) map[string]string {
	m := map[string]string{}
	for k, v := range map[string]string{
		"verdict": f.Verdict, "tool": f.Tool, "rule": f.Rule, "project": f.Project, "session": f.Session, "event": f.Event,
		"decided_by": f.DecidedBy, "agent": f.Host, "confirmed_by": f.ConfirmedBy,
	} {
		if v != "" {
			m[k] = v
		}
	}
	if f.Text != "" || len(f.AnyText) > 0 {
		m["text"] = "applied"
	}
	if !f.Since.IsZero() {
		m["since"] = f.Since.UTC().Format(layout)
	}
	if !f.Until.IsZero() {
		m["until"] = f.Until.UTC().Format(layout)
	}
	return m
}
