package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetcherGet(t *testing.T) {
	var gotUA string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte(strings.Repeat("a", 100)))
		case "/missing":
			http.NotFound(w, r)
		case "/plain":
			http.Redirect(w, r, "http://insecure.example/", http.StatusFound)
		}
	}))
	defer srv.Close()
	f := newFetcher(srv.Client())

	body, err := f.Get(context.Background(), srv.URL+"/ok", 10)
	if err != nil || len(body) != 10 {
		t.Errorf("body %d bytes, err %v", len(body), err)
	}
	if gotUA != defaultFetch.UserAgent {
		t.Errorf("user agent = %q", gotUA)
	}
	if _, err := f.Get(context.Background(), srv.URL+"/missing", 10); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
	if _, err := f.Get(context.Background(), srv.URL+"/plain", 10); err == nil {
		t.Error("a redirect to http was followed")
	}
	if _, err := f.Get(context.Background(), "://bad", 10); err == nil {
		t.Error("bad URL accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Get(ctx, srv.URL+"/ok", 10); err == nil {
		t.Error("cancelled context accepted")
	}
	if newHTTPClient().Timeout <= 0 {
		t.Error("the real client has no timeout")
	}
}

func TestFetchSettings(t *testing.T) {
	if defaultFetch.UserAgent == "" || defaultFetch.Timeout <= 0 || defaultFetch.RedirectScheme != "https" {
		t.Errorf("embedded settings: %+v", defaultFetch)
	}
	for name, in := range map[string]string{
		"empty":   "",
		"unknown": "user_agent: z\ntimeout: 1s\nredirect_scheme: https\nextra: 1\n",
		"missing": "user_agent: z\n",
		"badtime": "user_agent: z\ntimeout: soon\nredirect_scheme: https\n",
	} {
		if _, err := loadFetchSettings([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
