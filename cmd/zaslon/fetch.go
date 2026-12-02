package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed fetch.yml
var fetchYAML []byte

// fetchSettings is the typed form of fetch.yml.
type fetchSettings struct {
	UserAgent      string        `yaml:"user_agent"`
	Timeout        time.Duration `yaml:"timeout"`
	RedirectScheme string        `yaml:"redirect_scheme"`
}

// loadFetchSettings parses and validates the embedded settings.
func loadFetchSettings(data []byte) (fetchSettings, error) {
	var f fetchSettings
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("fetch settings: %w", err)
	}
	if f.UserAgent == "" || f.Timeout <= 0 || f.RedirectScheme == "" {
		return f, errBadFetchSettings
	}
	return f, nil
}

// defaultFetch holds the embedded settings, validated by a test and at start.
var defaultFetch = mustFetchSettings()

func mustFetchSettings() fetchSettings {
	f, err := loadFetchSettings(fetchYAML)
	if err != nil {
		panic(err) // an embedded file that is checked by a test
	}
	return f
}

var errBadFetchSettings = errors.New("fetch settings: every value must be set")

var errNotHTTPS = errors.New("refusing a redirect to a URL that is not https")

// httpFetcher is the real cli.Fetcher. It is the only network code of the
// binary and lives outside internal/ on purpose: the hook path never calls it.
type httpFetcher struct{ client *http.Client }

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultFetch.Timeout}
}

func newFetcher(c *http.Client) httpFetcher {
	cc := *c
	cc.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if req.URL.Scheme != defaultFetch.RedirectScheme {
			return errNotHTTPS
		}
		return nil
	}
	return httpFetcher{client: &cc}
}

// Get implements cli.Fetcher.
func (f httpFetcher) Get(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	req.Header.Set("User-Agent", defaultFetch.UserAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("fetch: %w", err)
	}
	return body, nil
}
