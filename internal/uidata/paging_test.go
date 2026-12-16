package uidata

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestSessionsPageByCursorAndStayPutWhenNewOnesArrive(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: fmt.Sprintf("s%d", i)})
	}
	f.refresh()
	first, err := f.store.Sessions(ctx, 0, 2)
	if err != nil || len(first.Items) != 2 || first.NextCursor == "" || first.Total != 5 {
		t.Fatalf("%+v %v", first, err)
	}
	// A session that becomes active now would shift an offset; the cursor must not move.
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Session: "s1"})
	f.refresh()
	ids := idsOf(first.Items)
	for page := first; page.NextCursor != ""; {
		var err error
		if page, err = f.store.Sessions(ctx, mustCursor(t, page.NextCursor), 2); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, idsOf(page.Items)...)
	}
	// The session ids are hashed by the audit log, so the reactivated one is found as the newest.
	newest, err := f.store.Sessions(ctx, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Errorf("%s twice", id)
		}
		seen[id] = true
	}
	// s1 became the newest session meanwhile: it is ahead of the cursor, so no later page repeats or moves it.
	if len(ids) != 4 || seen[newest.Items[0].ID] {
		t.Fatalf("pages hold %d sessions, reactivated one among them: %v", len(ids), seen[newest.Items[0].ID])
	}
}

func TestSearchGroupsPageByCursor(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: fmt.Sprintf("r.%d", i), Session: "sx", Preview: "git status"})
	}
	f.refresh()
	first, err := f.store.Search(ctx, "git", SearchPage{Group: GroupRule, Limit: 2})
	if err != nil || len(first.Groups) != 2 || first.NextCursor == "" || first.TotalGroups != 5 {
		t.Fatalf("%+v %v", first, err)
	}
	if first.Groups[0].Key != "r.5" || len(first.Groups[0].Items) != 1 {
		t.Fatalf("groups are newest first: %+v", first.Groups)
	}
	var keys []string
	page := first
	for len(keys) < 10 {
		for _, g := range page.Groups {
			keys = append(keys, g.Key)
		}
		if page.NextCursor == "" {
			break
		}
		page, err = f.store.Search(ctx, "git", SearchPage{Group: GroupRule, Before: mustCursor(t, page.NextCursor), Limit: 2})
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(keys, " "); got != "r.5 r.4 r.3 r.2 r.1" {
		t.Fatalf("keys %q", got)
	}
	if _, err := f.store.Search(ctx, "git", SearchPage{Group: "tool; DROP"}); err == nil {
		t.Error("an unknown group kind was accepted")
	}
}

func TestExportHoldsEveryMatchUpToTheCap(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for i := 1; i <= 7; i++ {
		f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "r.one", Preview: fmt.Sprintf("ls %d", i)})
	}
	f.refresh()
	f.store.cfg.Export.MaxRows = 5
	info, err := f.store.ExportInfoOf(ctx, Filter{})
	if err != nil || info.Total != 7 || info.Rows != 5 || !info.Truncated {
		t.Fatalf("%+v %v", info, err)
	}
	var buf bytes.Buffer
	if err := f.store.Export(ctx, Filter{}, FormatJSONL, &buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 5 || !strings.Contains(lines[0], "ls 7") || !strings.Contains(lines[4], "ls 3") {
		t.Fatalf("the cap keeps the newest: %q", lines)
	}
	f.store.cfg.Export.MaxRows = 100
	if info, _ = f.store.ExportInfoOf(ctx, Filter{}); info.Truncated || info.Rows != 7 {
		t.Fatalf("%+v", info)
	}
}

func TestExportCSVHasAHeaderAndNoFormulas(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "r.one", Preview: "=HYPERLINK(\"x\"), with comma", Project: "/p"})
	f.refresh()
	var buf bytes.Buffer
	if err := f.store.Export(context.Background(), Filter{}, FormatCSV, &buf); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(recs) != 2 {
		t.Fatalf("%v %v", recs, err)
	}
	if recs[0][0] != "id" || len(recs[0]) != len(recs[1]) {
		t.Fatalf("header %v row %v", recs[0], recs[1])
	}
	col := map[string]string{}
	for i, h := range recs[0] {
		col[h] = recs[1][i]
	}
	if col["preview"] != "'=HYPERLINK(\"x\"), with comma" || col["rule"] != "r.one" {
		t.Fatalf("%v", col)
	}
	if err := f.store.Export(context.Background(), Filter{}, "xml", &buf); err == nil {
		t.Error("an unknown format was accepted")
	}
}

func idsOf(rows []uiapi.SessionRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func mustCursor(t *testing.T, c string) int {
	t.Helper()
	n, err := DecodeCursor(c)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestExportHoldsOnlyTheMembersOfAnEventAndKeepsRedactionMarkers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const preview = "curl -H 'Authorization: [REDACTED:bearer]' https://example.test"
	f.add(audit.Entry{Tool: "Bash", Verdict: "allow", Rule: "r.one", Preview: preview, Session: "sx"})
	f.refresh()
	var event bytes.Buffer
	if err := json.NewEncoder(&event).Encode(uiapi.Event{}); err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	if err := json.Unmarshal(event.Bytes(), &want); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{FormatJSONL, FormatCSV} {
		var buf bytes.Buffer
		if err := f.store.Export(context.Background(), Filter{}, format, &buf); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(buf.String(), "[REDACTED:bearer]") || strings.Contains(buf.String(), "Authorization: Bearer") {
			t.Errorf("%s: the redacted preview changed: %s", format, buf.String())
		}
		if format != FormatJSONL {
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil || len(got) != len(want) {
			t.Fatalf("an exported event has %d members, the API event has %d: %v", len(got), len(want), err)
		}
		for k := range want {
			if _, ok := got[k]; !ok {
				t.Errorf("member %s is missing", k)
			}
		}
	}
}

func TestExportFiltersLikeTheActivityList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedDecisions()
	ctx := context.Background()
	for _, flt := range []Filter{{Verdict: "deny"}, {Rule: "git.reset-hard"}, {Text: "reset"}, {Session: "nope"}} {
		list, err := f.store.Activity(ctx, flt, 500)
		if err != nil {
			t.Fatal(err)
		}
		info, err := f.store.ExportInfoOf(ctx, flt)
		if err != nil || info.Total != list.Total {
			t.Errorf("%+v: export counts %d, list counts %d (%v)", flt, info.Total, list.Total, err)
		}
		var buf bytes.Buffer
		if err := f.store.Export(ctx, flt, FormatJSONL, &buf); err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(buf.String(), "\n"); got != list.Total {
			t.Errorf("%+v: export holds %d rows, list says %d", flt, got, list.Total)
		}
	}
}
