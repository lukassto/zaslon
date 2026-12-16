package uiapp

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/uiapi"
)

func TestSearchPagesAndRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	for _, q := range []uiapi.Query{{"q": "git"}, {"q": "git", "group": "session", "limit": "5"}, {"q": "git", "group": "rule", "cursor": "7"}, {}} {
		got, err := r.b.Search(ctx, q)
		if err != nil {
			t.Fatalf("%v: %v", q, err)
		}
		r.validated(t, "SearchResults", got)
	}
	for name, q := range map[string]uiapi.Query{
		"unknown group": {"q": "git", "group": "tool"},
		"bad cursor":    {"q": "git", "cursor": "x"},
	} {
		if _, err := r.b.Search(ctx, q); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSessionsAnswerWithTheCursorAndTheTotal(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	got, err := r.b.Sessions(context.Background(), uiapi.Query{"limit": "2", "cursor": "9"})
	if err != nil {
		t.Fatal(err)
	}
	r.validated(t, "SessionList", got)
	if _, err := r.b.Sessions(context.Background(), uiapi.Query{"cursor": "-1"}); code(err) != uiapi.CodeBadRequest {
		t.Fatalf("%v", err)
	}
}

func TestExportIsPreparedBeforeItWrites(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ctx := context.Background()
	cases := []struct {
		name       string
		q          uiapi.Query
		wantType   string
		wantName   string
		wantHeader string
	}{
		{"default is JSON lines", uiapi.Query{"verdict": "deny"}, "application/x-ndjson", "zaslon-activity.jsonl", ""},
		{"csv", uiapi.Query{"format": "csv", "since": "2026-12-01T00:00:00Z"}, "text/csv; charset=utf-8", "zaslon-activity.csv", "id,time,session,event,tool,verdict"},
	}
	for _, tc := range cases {
		job, err := r.b.Export(ctx, tc.q)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if job.ContentType != tc.wantType || job.Filename != tc.wantName || job.Truncated || job.Total != 0 {
			t.Errorf("%s: %+v", tc.name, job)
		}
		var buf bytes.Buffer
		if err := job.Write(ctx, &buf); err != nil || !strings.HasPrefix(buf.String(), tc.wantHeader) {
			t.Errorf("%s: %v %q", tc.name, err, buf.String())
		}
	}
	for name, q := range map[string]uiapi.Query{
		"unknown format": {"format": "xml"},
		"bad time":       {"since": "yesterday"},
	} {
		if _, err := r.b.Export(ctx, q); code(err) != uiapi.CodeBadRequest {
			t.Errorf("%s: %v", name, err)
		}
	}
}
