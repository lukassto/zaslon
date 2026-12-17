package uidata

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
)

func TestProjectOf(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, in, want string }{
		{"repository root", "/work/app", "/work/app"},
		{"plain working directory", "/tmp/scratch", "/tmp/scratch"},
		{"missing directory", "", ""},
		{"blank", "  \t", ""},
		{"trailing slash", "/work/app/", "/work/app"},
		{"dot segment", "/work/app/.", "/work/app"},
		{"double slash", "/work//app", "/work/app"},
		{"parent segment", "/work/other/../app", "/work/app"},
		{"root", "/", "/"},
		{"relative stays relative", "app/src/", "app/src"},
		{"symlink name is kept, never resolved", "/work/link-to-app", "/work/link-to-app"},
		{"windows drive", `C:\Users\me\app`, `C:\Users\me\app`},
		{"windows trailing separator", `C:\Users\me\app\`, `C:\Users\me\app`},
		{"windows drive root", `C:\`, `C:\`},
		{"unc share", `\\host\share\app\\`, `\\host\share\app`},
	}
	for _, tc := range cases {
		if got := ProjectOf(tc.in); got != tc.want {
			t.Errorf("%s: ProjectOf(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

// TestProjectOfIsStable keeps the clean-up idempotent, so a stored value
// compares equal to the same value cleaned again at query time.
func TestProjectOfIsStable(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"/a/b/", "/a//b", `D:\x\`, "", "rel/", "/", `C:\`} {
		once := ProjectOf(in)
		if twice := ProjectOf(once); twice != once {
			t.Errorf("%q: %q then %q", in, once, twice)
		}
	}
}

func (f *fixture) seedProjects() {
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: s1, Project: "/work/app", Rule: "r.one", Preview: "ls"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "ask", Session: s1, Project: "/work/app/", Rule: "r.two", Preview: "make"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "deny", Session: s1, Project: "/work/site", Rule: "r.two", Preview: "rm -rf x"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: s2, Project: "/work/site", Rule: "r.one", Preview: "ls"})
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: s2, Preview: "pwd"})
	f.refresh()
}

func TestProjectIsStoredCleanedAndCounted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	ctx := context.Background()
	all, err := f.store.Activity(ctx, Filter{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	// "/work/app" and "/work/app/" are one project; a call without one is no value.
	got := map[string]int{}
	for _, c := range all.Facets.Project {
		got[c.Value] = c.Count
	}
	if len(got) != 2 || got["/work/app"] != 2 || got["/work/site"] != 2 {
		t.Fatalf("project facet: %v", got)
	}
	one, err := f.store.Activity(ctx, Filter{Project: "/work/app/"}, 10)
	if err != nil || one.Total != 2 {
		t.Fatalf("a filter is cleaned like the stored value: %v %+v", err, one.Total)
	}
	// The facet ignores its own filter, so the other projects stay visible, and the other facets follow it.
	if len(one.Facets.Project) != 2 || len(one.Facets.Rule) != 2 {
		t.Errorf("facets under the project filter: %+v", one.Facets)
	}
	two, err := f.store.Activity(ctx, Filter{Project: "/work/app,/work/site"}, 10)
	if err != nil || two.Total != 4 {
		t.Fatalf("several projects: %v %d", err, two.Total)
	}
}

func TestSessionsFilterByProjectKeepTheWholeSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	ctx := context.Background()
	all, err := f.store.Sessions(ctx, "", 0, 10)
	if err != nil || all.Total != 2 {
		t.Fatalf("%v %+v", err, all)
	}
	app, err := f.store.Sessions(ctx, "/work/app", 0, 10)
	if err != nil || app.Total != 1 || len(app.Items) != 1 || app.Items[0].Calls != 3 {
		t.Fatalf("the session of the project counts all its calls: %v %+v", err, app)
	}
	if p := app.Items[0].Projects; len(p) != 2 {
		t.Errorf("projects of the row: %v", p)
	}
	site, err := f.store.Sessions(ctx, "/work/site", 0, 10)
	if err != nil || site.Total != 2 {
		t.Fatalf("%v %+v", err, site)
	}
	none, err := f.store.Sessions(ctx, "/nowhere", 0, 10)
	if err != nil || none.Total != 0 || len(none.Items) != 0 {
		t.Fatalf("%v %+v", err, none)
	}
	// A page of a filtered list continues where it stopped.
	first, err := f.store.Sessions(ctx, "/work/site", 0, 1)
	if err != nil || first.NextCursor == "" {
		t.Fatalf("%v %+v", err, first)
	}
	next, err := f.store.Sessions(ctx, "/work/site", mustCursor(t, first.NextCursor), 1)
	if err != nil || len(next.Items) != 1 || next.Items[0].ID == first.Items[0].ID {
		t.Fatalf("%v %+v", err, next)
	}
}

func TestSearchFiltersByProject(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	ctx := context.Background()
	page, err := f.store.SessionGroups(ctx, []string{"ls"}, "/work/site", 0, 0)
	if err != nil || page.Total != 1 || page.Groups[0].Count != 1 {
		t.Fatalf("%v %+v", err, page)
	}
	n, items, err := f.store.RuleCalls(ctx, "r.two", "/work/app")
	if err != nil || n != 1 || len(items) != 1 || items[0].Preview != "make" {
		t.Fatalf("%v %d %+v", err, n, items)
	}
	if n, _, err := f.store.RuleCalls(ctx, "r.two", ""); err != nil || n != 2 {
		t.Fatalf("without a project every call counts: %v %d", err, n)
	}
}

func TestProjectsViewAndSessionsViewCarryTheProject(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	ctx := context.Background()
	res, err := f.store.Query(ctx, "SELECT project, calls, allow, ask, deny, sessions FROM projects ORDER BY project", 10)
	if err != nil || len(res.Rows) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	if got := res.Rows[0]; got[0] != "/work/app" || got[1] != int64(2) || got[3] != int64(1) || got[5] != int64(1) {
		t.Errorf("row of the first project: %v", got)
	}
	res, err = f.store.Query(ctx, "SELECT projects FROM sessions WHERE projects LIKE '%/work/site%'", 10)
	if err != nil || len(res.Rows) != 2 {
		t.Fatalf("sessions view has a projects column: %v %+v", err, res)
	}
	res, err = f.store.Query(ctx, "SELECT count(*) FROM calls WHERE project = '/work/app'", 10)
	if err != nil || res.Rows[0][0] != int64(2) {
		t.Fatalf("calls view: %v %+v", err, res)
	}
}

func TestExportFiltersByProject(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	ctx := context.Background()
	info, err := f.store.ExportInfoOf(ctx, Filter{Project: "/work/site"})
	if err != nil || info.Total != 2 {
		t.Fatalf("%v %+v", err, info)
	}
	var buf bytes.Buffer
	if err := f.store.Export(ctx, Filter{Project: "/work/site"}, FormatJSONL, &buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || strings.Contains(buf.String(), "/work/app") {
		t.Errorf("export holds only the project: %q", buf.String())
	}
	buf.Reset()
	if err := f.store.Export(ctx, Filter{Project: "/work/app"}, FormatCSV, &buf); err != nil || strings.Count(buf.String(), "\n") != 3 {
		t.Errorf("csv: %v %q", err, buf.String())
	}
}

// TestAnOldIndexIsRebuiltForTheProjectColumn is the migration-free path: an
// index file of the previous format is dropped and filled again from the log.
func TestAnOldIndexIsRebuiltForTheProjectColumn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedProjects()
	if err := f.store.setMeta(context.Background(), f.store.db, metaFormat, "1"); err != nil {
		t.Fatal(err)
	}
	path := f.store.path
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	cfg, _ := DefaultConfig()
	s, err := Open(context.Background(), cfg, path, f.audit, f.store.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Activity(context.Background(), Filter{Project: "/work/app"}, 10); err != nil || got.Total != 2 {
		t.Fatalf("%v %+v", err, got.Total)
	}
}
