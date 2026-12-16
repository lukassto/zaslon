package uiserver

import (
	"net/http"
	"testing"
)

func TestExportStatesItsSizeInHeaders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, _ := r.login()
	rec := r.do(req{method: http.MethodGet, path: "/api/v1/activity/export", cookie: ck})
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := map[string]string{
		"Content-Type": "application/x-ndjson", "Content-Disposition": `attachment; filename="zaslon-activity.jsonl"`, "Cache-Control": "no-store",
		headerExportTotal: "3", headerExportRows: "1", headerExportTruncated: "true",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s: %q, want %q", k, got, v)
		}
	}
	if rec.Body.String() != "{\"id\":\"1\"}\n" {
		t.Errorf("body %q", rec.Body)
	}
}

func TestExportRefusesBeforeItWrites(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, _ := r.login()
	rec := r.do(req{method: http.MethodGet, path: "/api/v1/activity/export?format=bad", cookie: ck})
	if rec.Code != http.StatusBadRequest || code(t, rec) != "bad_request" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get(headerExportTotal) != "" {
		t.Error("a refused export carries size headers")
	}
}
