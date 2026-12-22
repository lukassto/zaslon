package uidata

import (
	"cmp"
	"context"
	"fmt"
	"strings"
)

// ApprovalUse is what the audit log says about one approval: how many calls it
// lowered and, when the entry that created it is in the log, who created it.
// Typed approvals leave no creation entry, so only their calls show.
type ApprovalUse struct {
	Lowered int
	// FirstMs and LastMs are the times of the first and the last call it lowered.
	FirstMs, LastMs int64
	// Created is set when the log holds the creation entry.
	Created   bool
	CreatedMs int64
	// Event is the event of the creation entry: release_create or learn_apply.
	Event string
	// Reason is the reason of the creation entry.
	Reason string
	// By is "ui" or "cli": who confirmed the creation.
	By string
	// Project and Shape are the ones of the creation entry or, without it, of
	// the first lowered call.
	Project, Shape string
	// Session is the hashed session id of the creation entry, set for a release of a session.
	Session string
	// Expires is the expiry that a creation entry states in its preview, empty
	// when it states none.
	Expires string
}

// creationEvents are the entries that create an approval or a classification.
const creationEvents = `('release_create', 'learn_apply')`

// ApprovalUses reads the use of every approval that the log mentions.
func (s *Store) ApprovalUses(ctx context.Context) (map[string]ApprovalUse, error) {
	out, err := s.loweredCalls(ctx)
	if err != nil {
		return nil, err
	}
	return out, s.creations(ctx, out)
}

// loweredCalls counts the calls each approval lowered.
func (s *Store) loweredCalls(ctx context.Context) (map[string]ApprovalUse, error) {
	out := map[string]ApprovalUse{}
	rows, err := s.db.QueryContext(ctx, `SELECT approval, count(*), min(t_ms), max(t_ms), coalesce(max(CASE WHEN shape <> '' THEN shape END), ''), coalesce(max(project), '')
FROM events WHERE event = 'pre' AND approval <> '' GROUP BY approval`)
	if err != nil {
		return nil, fmt.Errorf("uidata: approval use: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var u ApprovalUse
		if err := rows.Scan(&id, &u.Lowered, &u.FirstMs, &u.LastMs, &u.Shape, &u.Project); err != nil {
			return nil, wrap(err)
		}
		out[id] = u
	}
	return out, wrap(rows.Err())
}

// creations adds what the creation entries say to the use of their approvals.
func (s *Store) creations(ctx context.Context, out map[string]ApprovalUse) error {
	made, err := s.db.QueryContext(ctx, `SELECT approval, event, reason, confirmed_by, project, shape, preview, session, t_ms FROM events WHERE approval <> '' AND event IN `+creationEvents+` ORDER BY seq`)
	if err != nil {
		return fmt.Errorf("uidata: approval creation: %w", err)
	}
	defer func() { _ = made.Close() }()
	for made.Next() {
		var id, ev, reason, confirmed, project, shape, preview, session string
		var ms int64
		if err := made.Scan(&id, &ev, &reason, &confirmed, &project, &shape, &preview, &session, &ms); err != nil {
			return wrap(err)
		}
		u := out[id]
		u.Created, u.CreatedMs, u.Event, u.Reason = true, ms, ev, reason
		u.By, u.Session = creator(confirmed, reason), session
		u.Project, u.Shape = cmp.Or(project, u.Project), cmp.Or(shape, u.Shape)
		u.Expires = strings.TrimPrefix(preview, "expires ")
		if u.Expires == preview {
			u.Expires = ""
		}
		out[id] = u
	}
	return wrap(made.Err())
}

// creator says who confirmed a creation: the entry of a release ends its
// reason with ui or cli ("release.dir.ui"), the entry of a learned approval
// names the client in confirmed_by.
func creator(confirmedBy, reason string) string {
	if confirmedBy == "ui" || confirmedBy == "cli" {
		return confirmedBy
	}
	if i := strings.LastIndexByte(reason, '.'); i >= 0 && strings.HasPrefix(reason, "release.") {
		if by := reason[i+1:]; by == "ui" || by == "cli" {
			return by
		}
	}
	return ""
}

// GrantUse is what the log says about the use of one grant.
type GrantUse struct {
	Uses   int
	LastMs int64
}

// GrantUses counts the audit entries `grant` with the reason used:ID, the entry
// the hook writes when a grant lets a write pass. The key is the id of the reason.
func (s *Store) GrantUses(ctx context.Context) (map[string]GrantUse, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT substr(reason, 6), count(*), max(t_ms) FROM events WHERE event = 'grant' AND reason LIKE 'used:%' GROUP BY reason`)
	if err != nil {
		return nil, fmt.Errorf("uidata: grant use: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]GrantUse{}
	for rows.Next() {
		var id string
		var u GrantUse
		if err := rows.Scan(&id, &u.Uses, &u.LastMs); err != nil {
			return nil, wrap(err)
		}
		out[id] = u
	}
	return out, wrap(rows.Err())
}
