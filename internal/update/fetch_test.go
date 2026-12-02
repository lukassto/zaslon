package update

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// roundTrip adapts a function to HTTPClient.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) Do(r *http.Request) (*http.Response, error) { return f(r) }

func respond(status int, body string, hdr map[string]string) *http.Response {
	h := http.Header{}
	for k, v := range hdr {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)),
		ContentLength: -1,
	}
}

func splitHostConfig(t *testing.T) Config {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.APIBaseURL = "https://api.example.test"
	cfg.AllowedHosts = []string{"api.example.test", "dl.example.test"}
	return cfg
}

func TestTokenNotSentToDownloadHost(t *testing.T) {
	cfg := splitHostConfig(t)
	var seen []string
	h := roundTrip(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.Host+"="+r.Header.Get("Authorization")+"|"+r.Header.Get("User-Agent"))
		if r.URL.Host == "api.example.test" {
			return respond(302, "", map[string]string{"Location": "https://dl.example.test/x"}), nil
		}
		return respond(200, "data", nil), nil
	})
	g, err := NewGitHub(cfg, h, func(string) string { return "tok" }, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := g.Download(t.Context(), "https://api.example.test/start", &buf, 100); err != nil {
		t.Fatal(err)
	}
	want := []string{"api.example.test=Bearer tok|zaslon-update/1.0.0", "dl.example.test=|zaslon-update/1.0.0"}
	if strings.Join(seen, ",") != strings.Join(want, ",") {
		t.Fatalf("seen = %v", seen)
	}
}

func TestFetchGuards(t *testing.T) {
	cfg := splitHostConfig(t)
	tests := []struct {
		name string
		url  string
		resp func() *http.Response
		err  error
		want error
	}{
		{"plain http", "http://api.example.test/x", nil, nil, ErrInsecureURL},
		{"other host", "https://evil.test/x", nil, nil, ErrHostNotAllowed},
		{"user info", "https://u:p@api.example.test/x", nil, nil, ErrHostNotAllowed},
		{"relative redirect ok then 404", "https://api.example.test/x", func() *http.Response { return respond(404, "", nil) }, nil, ErrNoRelease},
		{"redirect without location", "https://api.example.test/x", func() *http.Response { return respond(302, "", nil) }, nil, ErrHTTPStatus},
		{"http error", "https://api.example.test/x", func() *http.Response { return respond(503, "", nil) }, nil, ErrHTTPStatus},
		{"transport error", "https://api.example.test/x", nil, errors.New("boom"), nil},
		{"declared too large", "https://api.example.test/x", func() *http.Response {
			r := respond(200, "x", nil)
			r.ContentLength = 1000
			return r
		}, nil, ErrTooLarge},
		{"stream too large", "https://api.example.test/x", func() *http.Response { return respond(200, strings.Repeat("x", 11), nil) }, nil, ErrTooLarge},
		{"final url downgraded by client", "https://api.example.test/x", func() *http.Response {
			r := respond(200, "x", nil)
			r.Request = &http.Request{URL: mustURL(t, "http://api.example.test/y")}
			return r
		}, nil, ErrInsecureURL},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := roundTrip(func(*http.Request) (*http.Response, error) {
				if tc.resp == nil {
					return nil, tc.err
				}
				return tc.resp(), tc.err
			})
			g, err := NewGitHub(cfg, h, nil, "1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			err = g.Download(t.Context(), tc.url, io.Discard, 10)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRelativeRedirectIsResolved(t *testing.T) {
	cfg := splitHostConfig(t)
	n := 0
	h := roundTrip(func(r *http.Request) (*http.Response, error) {
		if n++; n == 1 {
			return respond(301, "", map[string]string{"Location": "/other"}), nil
		}
		if r.URL.String() != "https://api.example.test/other" {
			t.Errorf("url = %s", r.URL)
		}
		return respond(200, "ok", nil), nil
	})
	g, _ := NewGitHub(cfg, h, nil, "1.0.0")
	if err := g.Download(t.Context(), "https://api.example.test/x", io.Discard, 10); err != nil {
		t.Fatal(err)
	}
}

func TestNewGitHubRejectsBadBaseURL(t *testing.T) {
	cfg := splitHostConfig(t)
	cfg.APIBaseURL = "://bad"
	if _, err := NewGitHub(cfg, nil, nil, "1"); err == nil {
		t.Fatal("want error")
	}
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
