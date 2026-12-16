package uidata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// ErrRefused is the error of a statement that the Query page does not run.
var ErrRefused = errors.New("uidata: statement refused")

var firstWord = regexp.MustCompile(`(?is)^\s*(select|with)\b`)

// forbidden are words that a read-only statement has no use for. The read-only
// connection is the real barrier, this check only gives a clear message.
var forbidden = regexp.MustCompile(`(?i)\b(attach|detach|pragma|load_extension|vacuum|insert|update|delete|drop|create|alter|replace|reindex)\b`)

// checkSQL accepts one SELECT statement: no second statement, no write.
func (s *Store) checkSQL(q string) error {
	q = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(q), ";"))
	switch {
	case q == "":
		return fmt.Errorf("%w: empty statement", ErrRefused)
	case len(q) > s.cfg.Query.MaxSQLBytes:
		return fmt.Errorf("%w: longer than %d bytes", ErrRefused, s.cfg.Query.MaxSQLBytes)
	case strings.Contains(q, ";"):
		return fmt.Errorf("%w: one statement only", ErrRefused)
	case !firstWord.MatchString(q):
		return fmt.Errorf("%w: only SELECT is allowed", ErrRefused)
	case forbidden.MatchString(q):
		return fmt.Errorf("%w: the statement uses a word that is not read-only", ErrRefused)
	}
	return nil
}

// readOnly opens the connection of the Query page: the file read-only, query_only
// on, and a single connection so that a statement cannot be raced.
func (s *Store) readOnly() (*sql.DB, error) {
	if s.ro != nil {
		return s.ro, nil
	}
	dsn := "file:" + (&url.URL{Path: s.path}).EscapedPath() + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(" + strconv.Itoa(s.cfg.Index.BusyTimeoutMs) + ")"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("uidata: open read-only: %w", err)
	}
	db.SetMaxOpenConns(1)
	s.ro = db
	return db, nil
}

// Views describes the views of the Query page.
func (s *Store) Views(ctx context.Context) (uiapi.QueryViews, error) {
	out := uiapi.QueryViews{Views: []uiapi.View{}, MaxRows: s.cfg.Query.MaxRows, TimeoutMs: s.cfg.Query.TimeoutMs}
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY name`)
	if err != nil {
		return out, fmt.Errorf("uidata: views: %w", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			_ = rows.Close()
			return out, wrap(err)
		}
		names = append(names, n)
	}
	_ = rows.Close()
	descriptions := viewDescriptions()
	for _, n := range names {
		v := uiapi.View{Name: n, Description: descriptions[n], Columns: []uiapi.ViewColumn{}}
		cols, err := s.db.QueryContext(ctx, `SELECT name, type FROM pragma_table_info(?)`, n)
		if err != nil {
			return out, fmt.Errorf("uidata: columns of %s: %w", n, err)
		}
		for cols.Next() {
			var c uiapi.ViewColumn
			if err := cols.Scan(&c.Name, &c.Type); err != nil {
				_ = cols.Close()
				return out, wrap(err)
			}
			v.Columns = append(v.Columns, c)
		}
		_ = cols.Close()
		out.Views = append(out.Views, v)
	}
	return out, nil
}

func viewDescriptions() map[string]string {
	return map[string]string{
		"calls":     "Every call the guard judged, one row each.",
		"decisions": "Verdicts per day.",
		"rules":     "How often each rule decided, and when.",
		"approvals": "Calls that an approval lowered from ask to allow.",
		"releases":  "Entries of scoped releases.",
		"sessions":  "One row per session, with the projects it worked in.",
		"projects":  "One row per project: calls, verdicts and sessions.",
		"learn":     "Learn suggestions that were applied or dismissed.",
		"probation": "Learned approvals and the calls they lowered since.",
	}
}

// Query runs one read-only statement. limit is the most rows returned, capped
// by the configuration. The statement is stopped after the configured time.
func (s *Store) Query(ctx context.Context, q string, limit int) (uiapi.QueryResult, error) {
	out := uiapi.QueryResult{Columns: []string{}, Rows: [][]any{}}
	if err := s.checkSQL(q); err != nil {
		return out, err
	}
	if limit <= 0 {
		limit = s.cfg.Query.DefaultLimit
	}
	limit = min(limit, s.cfg.Query.MaxRows)
	s.mu.Lock()
	db, err := s.readOnly()
	s.mu.Unlock()
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.Query.TimeoutMs)*time.Millisecond)
	defer cancel()
	start := s.now()
	conn, err := s.limitedConn(ctx, db)
	if err != nil {
		return out, err
	}
	defer func() { _ = conn.Close() }()
	rows, err := conn.QueryContext(ctx, q)
	if err != nil {
		return out, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	defer func() { _ = rows.Close() }()
	if out.Columns, err = rows.Columns(); err != nil {
		return out, wrap(err)
	}
	if err := s.collect(rows, &out, limit); err != nil {
		return out, err
	}
	out.ElapsedMs = int(s.now().Sub(start).Milliseconds())
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return out, nil
}

// limitedConn takes the connection and sets SQLite's length limit on it. The
// limit is per connection and SQLite checks it before it builds a value, so a
// huge cell fails as a statement error instead of filling the memory.
func (s *Store) limitedConn(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, wrap(err)
	}
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, s.cfg.Query.MaxCellBytes); err != nil {
		_ = conn.Close()
		return nil, wrap(err)
	}
	return conn, nil
}

// collect reads the rows into out: at most limit of them and at most
// max_result_bytes of text, and says in Truncated when it stopped early.
func (s *Store) collect(rows *sql.Rows, out *uiapi.QueryResult, limit int) error {
	size := 0
	for rows.Next() {
		if len(out.Rows) == limit {
			out.Truncated = true
			break
		}
		row, err := scanAny(rows, len(out.Columns))
		if err != nil {
			return err
		}
		if size += rowBytes(row); size > s.cfg.Query.MaxResultBytes {
			out.Truncated = true
			break
		}
		out.Rows = append(out.Rows, row)
	}
	return nil
}

// rowBytes is the size of the text of a row, what the answer will carry.
func rowBytes(row []any) int {
	n := 0
	for _, v := range row {
		if str, ok := v.(string); ok {
			n += len(str)
		} else {
			n += 8
		}
	}
	return n
}

func scanAny(rows *sql.Rows, n int) ([]any, error) {
	vals := make([]any, n)
	ptrs := make([]any, n)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, wrap(err)
	}
	for i, v := range vals {
		if b, ok := v.([]byte); ok {
			vals[i] = string(b)
		}
	}
	return vals, nil
}
