package uiserver

import (
	"net/http"
	"testing"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// TestLanguageWishReachesTheBackend: the server only passes the wish on, the
// backend decides. Reads and changes both carry it.
func TestLanguageWishReachesTheBackend(t *testing.T) {
	r := newRig(t)
	ck, key := r.login()
	cases := []struct {
		name string
		path string
		hdr  map[string]string
		want uiapi.Lang
	}{
		{"none", "/api/v1/needs-you", nil, uiapi.Lang{}},
		{"header", "/api/v1/needs-you", map[string]string{"Accept-Language": "de-DE,de;q=0.9"}, uiapi.Lang{Accept: "de-DE,de;q=0.9"}},
		{"parameter", "/api/v1/needs-you?lang=ru", nil, uiapi.Lang{Param: "ru"}},
		{"both", "/api/v1/needs-you?lang=ru", map[string]string{"Accept-Language": "de"}, uiapi.Lang{Param: "ru", Accept: "de"}},
	}
	for _, c := range cases {
		hdr := map[string]string{"X-Zaslon-CSRF": key}
		for k, v := range c.hdr {
			hdr[k] = v
		}
		rec := r.do(req{method: http.MethodGet, path: c.path, cookie: ck, hdr: hdr})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.name, rec.Code, rec.Body)
		}
		if r.fb.lang != c.want {
			t.Errorf("%s: backend saw %+v, want %+v", c.name, r.fb.lang, c.want)
		}
	}
}
