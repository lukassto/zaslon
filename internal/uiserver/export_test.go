package uiserver

import (
	"net/http"
	"strings"
	"testing"
)

func TestExportStatesItsSizeInHeaders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	rec := r.read("/api/v1/activity/export", ck, key)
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
	ck, key := r.login()
	rec := r.read("/api/v1/activity/export?format=bad", ck, key)
	if rec.Code != http.StatusBadRequest || code(t, rec) != "bad_request" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get(headerExportTotal) != "" {
		t.Error("a refused export carries size headers")
	}
}

func TestBundleExportUsesTheSameRouteAndHeaders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	rec := r.read("/api/v1/activity/export?format=bundle", ck, key)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := map[string]string{
		"Content-Type": "application/json", "Content-Disposition": `attachment; filename="zaslon-audit-bundle.json"`, "Cache-Control": "no-store",
		headerExportTotal: "3", headerExportRows: "1", headerExportTruncated: "true",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s: %q, want %q", k, got, v)
		}
	}
}

func TestBundleRefusalCarriesItsReason(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	ck, key := r.login()
	rec := r.read("/api/v1/activity/export?format=bundle&verdict=none", ck, key)
	if rec.Code != http.StatusConflict || code(t, rec) != "conflict" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"reason":"no_anchor"`) || rec.Header().Get(headerExportTotal) != "" {
		t.Errorf("%s %v", rec.Body, rec.Header())
	}
}
