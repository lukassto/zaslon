package uidata

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

var s1, s2 = audit.HashSession("first"), audit.HashSession("second")

var t0 = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

type fixture struct {
	t     *testing.T
	dir   string
	audit string
	log   *audit.Log
	store *Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "audit.jsonl")
	lg, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), cfg, filepath.Join(dir, "ui-index.sqlite"), path, func() time.Time { return t0 })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return &fixture{t: t, dir: dir, audit: path, log: lg, store: s}
}

func (f *fixture) add(e audit.Entry) {
	f.t.Helper()
	if e.Event == "" {
		e.Event = "pre"
	}
	if e.Version == 0 {
		e.Version = 1
	}
	if err := f.log.Append(e); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) refresh() []audit.Entry {
	f.t.Helper()
	fresh, err := f.store.Refresh(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	return fresh
}

func TestIndexFollowsTheLog(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.store.Refresh(ctx); err != nil || f.store.Status().State != "ready" || f.store.Status().Entries != 0 {
		t.Fatalf("no log yet is an empty index, got %v %+v", err, f.store.Status())
	}
	for i := 0; i < 3; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "", Session: "sess", Preview: fmt.Sprintf("ls dir%d", i)})
	}
	if got := f.refresh(); len(got) != 3 {
		t.Fatalf("first refresh returned %d entries", len(got))
	}
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Rule: "git.force-push", Session: "sess", Preview: "git push --force origin main", Project: "/work/p"})
	if got := f.refresh(); len(got) != 1 || got[0].Rule != "git.force-push" {
		t.Fatalf("incremental refresh returned %+v", got)
	}
	st := f.store.Status()
	if st.State != "ready" || st.Entries != 4 || st.ChainOK == nil || !*st.ChainOK {
		t.Fatalf("status %+v", st)
	}
	if got := f.refresh(); len(got) != 0 {
		t.Fatalf("nothing new, got %d", len(got))
	}
}

func TestRebuildAfterTheLogChanged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := 0; i < 4; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow"})
	}
	f.refresh()
	// The log is replaced by a shorter one: the saved position is gone.
	if err := os.Remove(f.audit); err != nil {
		t.Fatal(err)
	}
	lg, err := audit.Open(f.audit)
	if err != nil {
		t.Fatal(err)
	}
	f.log = lg
	f.add(audit.Entry{Tool: "Read", Verdict: "allow"})
	f.refresh()
	if st := f.store.Status(); st.Entries != 1 || st.State != "ready" {
		t.Fatalf("status after the rebuild %+v", st)
	}
	l, err := f.store.Activity(context.Background(), Filter{}, 10)
	if err != nil || l.Total != 1 || l.Items[0].Tool != "Read" {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestACorruptLogIsAnErrorNotAPartialPicture(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "deny", Rule: "x.y"})
	raw, _ := os.ReadFile(f.audit)
	if err := os.WriteFile(f.audit, []byte(strings.Replace(string(raw), `"deny"`, `"allow"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Refresh(context.Background()); err == nil {
		t.Fatal("a rewritten entry was indexed")
	}
	if st := f.store.Status(); st.State != "error" || st.ChainOK == nil || *st.ChainOK {
		t.Fatalf("status %+v", st)
	}
}

func TestActivityFiltersFacetsAndPaging(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 0; i < 7; i++ {
		v, rule := "allow", ""
		if i%3 == 0 {
			v, rule = "ask", "git.reset-hard"
		}
		f.add(audit.Entry{Tool: "Bash", Verdict: v, Rule: rule, Project: "/work/p", Preview: fmt.Sprintf("cmd number %d", i), Shape: "Bash git reset --hard <arg>"})
	}
	f.add(audit.Entry{Event: "post", Tool: "Bash"})
	f.refresh()
	all, err := f.store.Activity(ctx, Filter{}, 3)
	if err != nil || len(all.Items) != 3 || all.NextCursor == "" || all.Total != 7 {
		t.Fatalf("%+v %v", all, err)
	}
	cur, _ := DecodeCursor(all.NextCursor)
	next, _ := f.store.Activity(ctx, Filter{Before: cur}, 3)
	if next.Items[0].ID >= all.Items[2].ID && len(next.Items[0].ID) == len(all.Items[2].ID) {
		t.Fatalf("the next page repeats: %s after %s", next.Items[0].ID, all.Items[2].ID)
	}
	asks, _ := f.store.Activity(ctx, Filter{Verdict: "ask"}, 10)
	if asks.Total != 3 {
		t.Fatalf("asks %d", asks.Total)
	}
	// The verdict facet ignores its own filter, so the other choice stays visible.
	if len(asks.Facets.Verdict) != 2 {
		t.Fatalf("facets %+v", asks.Facets.Verdict)
	}
	posts, _ := f.store.Activity(ctx, Filter{Event: "post"}, 10)
	every, _ := f.store.Activity(ctx, Filter{Event: EventAll}, 50)
	if posts.Total != 1 || every.Total != 8 {
		t.Fatalf("posts %d every %d", posts.Total, every.Total)
	}
}

func TestFullTextSearchIsSafe(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Preview: "kubectl delete namespace prod"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Preview: "ls -la"})
	f.refresh()
	for _, tc := range []struct {
		q    string
		want int
	}{{"kubectl", 1}, {"kube", 1}, {"namespace prod", 1}, {"nothing", 0}, {"", 2}} {
		got, err := f.store.Activity(ctx, Filter{Text: tc.q}, 10)
		if err != nil || got.Total != tc.want {
			t.Errorf("%q: %d %v, want %d", tc.q, got.Total, err, tc.want)
		}
	}
	// Characters with a meaning in FTS5 must be plain text.
	for _, q := range []string{`"`, `kubectl OR`, `NEAR(`, `preview:x`, `*`, `-a`, `a" OR "b`} {
		if _, err := f.store.Activity(ctx, Filter{Text: q}, 10); err != nil {
			t.Errorf("%q broke the search: %v", q, err)
		}
	}
}

func TestOverviewTopNPlusOther(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Now().UTC()
	_ = now
	for i := 0; i < 9; i++ {
		for j := 0; j <= i; j++ {
			f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Rule: fmt.Sprintf("rule.n%d", i)})
		}
	}
	f.refresh()
	// The entries carry the time of the write: take "now" from the clock the log used.
	o, err := f.store.Overview(context.Background(), 7, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	b := o.Breakdowns.Rules
	if b.Total != 45 || len(b.Buckets) != 7 || !b.Buckets[6].Other || b.Buckets[6].Key != "Other" {
		t.Fatalf("breakdown %+v", b)
	}
	sum := 0
	for _, x := range b.Buckets {
		sum += x.Count
	}
	if sum != 45 || b.Buckets[0].Count != 9 {
		t.Fatalf("buckets %+v", b.Buckets)
	}
	if o.Totals.Calls != 45 || o.Totals.Ask != 45 || len(o.Series) < 7 {
		t.Fatalf("totals %+v series %d", o.Totals, len(o.Series))
	}
}

func TestTopWithOtherTable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		in    []int
		n     int
		other bool
	}{{"fewer than n", []int{3, 2}, 5, false}, {"exactly n", []int{3, 2, 1}, 3, false}, {"more than n", []int{5, 4, 3, 2, 1}, 3, true}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var in []bucketIn
			total := 0
			for i, c := range tc.in {
				in = append(in, bucketIn{strconv.Itoa(i), c})
				total += c
			}
			out := TopWithOther(toBuckets(in), tc.n, total)
			if has := len(out) > 0 && out[len(out)-1].Other; has != tc.other {
				t.Fatalf("other=%v want %v: %+v", has, tc.other, out)
			}
		})
	}
}

func TestSessions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "first", Project: "/a"})
	f.add(audit.Entry{Tool: "Read", Verdict: "deny", Session: "first", Project: "/a", Tainted: true})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Session: "second", Project: "/b"})
	f.refresh()
	l, err := f.store.Sessions(ctx, "", 0, 10)
	if err != nil || len(l.Items) != 2 || l.Items[0].ID != s2 {
		t.Fatalf("%+v %v", l, err)
	}
	d, err := f.store.Session(ctx, s1)
	if err != nil || d.Session.Calls != 2 || !d.Session.Tainted || len(d.Lanes) != 2 || d.Session.Deny != 1 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := f.store.Session(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestQueryIsReadOnlyAndBounded(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "r.one"})
	}
	f.refresh()
	res, err := f.store.Query(ctx, `SELECT rule, calls FROM rules`, 0)
	if err != nil || len(res.Rows) != 1 || res.Columns[0] != "rule" {
		t.Fatalf("%+v %v", res, err)
	}
	lim, _ := f.store.Query(ctx, `SELECT seq FROM calls`, 2)
	if len(lim.Rows) != 2 || !lim.Truncated {
		t.Fatalf("limit: %+v", lim)
	}
	refused := []string{
		``, `DELETE FROM events`, `DROP TABLE events`, `INSERT INTO events(seq) VALUES (1)`, `UPDATE events SET rule = 'x'`,
		`SELECT 1; DELETE FROM events`, `ATTACH DATABASE 'x.db' AS x`, `PRAGMA writable_schema = 1`, `WITH x AS (SELECT 1) DELETE FROM events`,
		`SELECT load_extension('x')`, `CREATE TABLE t (a)`, `VACUUM`, strings.Repeat("SELECT 1 ", 2000),
	}
	for _, q := range refused {
		if _, err := f.store.Query(ctx, q, 0); !errors.Is(err, ErrRefused) {
			t.Errorf("%.40q: got %v, want a refusal", q, err)
		}
	}
	// Even a statement that slips past the word check cannot write: the connection is read-only.
	if _, err := f.store.Query(ctx, `SELECT 1 WHERE 1 = (SELECT count(*) FROM events); `, 0); err != nil {
		t.Fatalf("a trailing semicolon is fine: %v", err)
	}
	l, _ := f.store.Activity(ctx, Filter{}, 10)
	if l.Total != 5 {
		t.Fatalf("the index changed: %d", l.Total)
	}
}

func TestQueryRefusesAHugeCellAndCapsTheResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow"})
	f.refresh()
	ctx := context.Background()
	f.store.cfg.Query.MaxCellBytes = 4096
	f.store.cfg.Query.MaxResultBytes = 10000
	// SQLite itself refuses to build the value: nothing of this size is allocated.
	for _, q := range []string{`SELECT hex(zeroblob(500000000))`, `SELECT zeroblob(500000000)`, `SELECT replace(hex(zeroblob(2000)), '0', 'ab')`} {
		if _, err := f.store.Query(ctx, q, 0); err == nil {
			t.Errorf("%.40q ran", q)
		}
	}
	// A cell below the limit works, and many of them stop at the total.
	res, err := f.store.Query(ctx, `SELECT hex(zeroblob(1000)) AS a FROM calls, (SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4 UNION ALL SELECT 5 UNION ALL SELECT 6)`, 0)
	if err != nil || len(res.Rows) != 5 || !res.Truncated {
		t.Fatalf("%d rows, truncated %v, %v", len(res.Rows), res.Truncated, err)
	}
	// The limit does not stay on the connection for the next call.
	f.store.cfg.Query.MaxCellBytes = 1 << 20
	if _, err := f.store.Query(ctx, `SELECT hex(zeroblob(3000))`, 0); err != nil {
		t.Fatalf("the next call kept the old limit: %v", err)
	}
}

func TestQueryStopsAfterTheTimeLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.store.cfg.Query.TimeoutMs = 50
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow"})
	f.refresh()
	start := time.Now()
	_, err := f.store.Query(context.Background(), `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT count(*) FROM c`, 0)
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("an endless statement ended with %v after %v", err, time.Since(start))
	}
}

func TestViewsExist(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	v, err := f.store.Views(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, x := range v.Views {
		have[x.Name] = len(x.Columns) > 0
	}
	for _, want := range []string{"calls", "decisions", "rules", "approvals", "releases", "sessions", "projects", "probation", "learn"} {
		if !have[want] {
			t.Errorf("view %s is missing or has no columns", want)
		}
		// Every view must run, also on an empty index.
		if _, err := f.store.Query(context.Background(), "SELECT * FROM "+want, 1); err != nil {
			t.Errorf("view %s: %v", want, err)
		}
	}
}

func TestIndexFileIsPrivateAndReplacedWhenDamaged(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg, _ := DefaultConfig()
	path := filepath.Join(dir, "ui-index.sqlite")
	if err := os.WriteFile(path, []byte("this is not a database at all, just text that is long enough to look like a header"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), cfg, path, filepath.Join(dir, "audit.jsonl"), time.Now)
	if err != nil {
		t.Fatalf("a damaged index must be replaced: %v", err)
	}
	defer func() { _ = s.Close() }()
	fi, err := os.Stat(path)
	if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("%v %v", fi, err)
	}
}

func TestConfigRejectsBadValues(t *testing.T) {
	t.Parallel()
	if _, err := ParseConfig([]byte("version: 1\nunknown: 1\n")); err == nil {
		t.Fatal("an unknown key was accepted")
	}
	c, _ := DefaultConfig()
	c.Query.DefaultLimit = c.Query.MaxRows + 1
	if c.Validate() == nil {
		t.Fatal("a default limit above the maximum was accepted")
	}
}

func TestActivityCursorWalksAFilteredSelectionOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 0; i < 11; i++ {
		v := "allow"
		if i%2 == 0 {
			v = "ask"
		}
		f.add(audit.Entry{Tool: "Bash", Verdict: v, Project: "/work/p", Preview: fmt.Sprintf("cmd number %d", i), Shape: "Bash ls"})
	}
	f.refresh()
	sel := Filter{Verdict: "ask"}
	seen := map[string]bool{}
	for page := 0; page < 10; page++ {
		out, err := f.store.Activity(ctx, sel, 2)
		if err != nil {
			t.Fatal(err)
		}
		// The total describes the selection, so it is the same on every page.
		if out.Total != 6 {
			t.Fatalf("page %d: total %d, want 6", page, out.Total)
		}
		for _, e := range out.Items {
			if seen[e.ID] {
				t.Fatalf("page %d repeats %s", page, e.ID)
			}
			seen[e.ID] = true
		}
		if out.NextCursor == "" {
			break
		}
		cur, err := DecodeCursor(out.NextCursor)
		if err != nil {
			t.Fatal(err)
		}
		sel.Before = cur
	}
	if len(seen) != 6 {
		t.Fatalf("walked %d events, want 6", len(seen))
	}
}

func TestGrantUsesCountTheUsedEntriesPerGrant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Event: "grant", Reason: "created:feedfacecafe0001"})
	f.add(audit.Entry{Event: "grant", Reason: "used:feedfacecafe0001", Rule: "persistence.config-file-write"})
	f.add(audit.Entry{Event: "grant", Reason: "used:feedfacecafe0001", Rule: "persistence.config-file-write"})
	f.add(audit.Entry{Event: "grant", Reason: "used:feedfacecafe0002"})
	f.refresh()
	got, err := f.store.GrantUses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["feedfacecafe0001"].Uses != 2 || got["feedfacecafe0002"].Uses != 1 || got["feedfacecafe0001"].LastMs == 0 {
		t.Errorf("%+v", got)
	}
}
