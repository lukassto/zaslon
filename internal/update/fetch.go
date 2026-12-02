package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// fetcher performs guarded GET requests: TLS only, allowed hosts only, every
// redirect checked, every body size capped, the token sent to the API host only.
type fetcher struct {
	http      HTTPClient
	cfg       Config
	token     string
	userAgent string
	apiHost   string
}

func newFetcher(cfg Config, h HTTPClient, env func(string) string, currentVersion string) (*fetcher, error) {
	api, err := url.Parse(cfg.APIBaseURL)
	if err != nil {
		return nil, fmt.Errorf("api_base_url: %w", err)
	}
	f := &fetcher{
		http:      h,
		cfg:       cfg,
		userAgent: expand(cfg.UserAgent, map[string]string{"version": currentVersion}),
		apiHost:   api.Hostname(),
	}
	if env != nil && cfg.TokenEnv != "" {
		f.token = env(cfg.TokenEnv)
	}
	return f, nil
}

// get fetches rawURL into w. timeout bounds the whole transfer including the
// body, max caps the body.
func (f *fetcher) get(ctx context.Context, rawURL, accept string, w io.Writer, limit int64, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cur := rawURL
	for hop := 0; hop <= f.cfg.Limits.MaxRedirects; hop++ {
		next, err := f.once(ctx, cur, accept, w, limit)
		if err != nil {
			return err
		}
		if next == "" {
			return nil
		}
		cur = next
	}
	return newErr(ErrTooManyRedirects, "error.too_many_redirects")
}

// once sends one request. It returns the next URL when the answer is a
// redirect, and an empty string once the body was copied.
func (f *fetcher) once(ctx context.Context, rawURL, accept string, w io.Writer, limit int64) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", newErr(ErrInsecureURL, "error.insecure_url", "url", "unparsable")
	}
	if err := checkURL(u, f.cfg.AllowedHosts); err != nil {
		return "", err
	}
	resp, err := f.send(ctx, u, accept)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.Request != nil && resp.Request.URL != nil {
		if err := checkURL(resp.Request.URL, f.cfg.AllowedHosts); err != nil {
			return "", err
		}
	}
	if isRedirect(resp.StatusCode) {
		return f.redirectTarget(u, resp)
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", newErr(ErrNoRelease, "error.no_release")
	}
	if resp.StatusCode != http.StatusOK {
		return "", newErr(ErrHTTPStatus, "error.http_status", "status", strconv.Itoa(resp.StatusCode), "host", u.Hostname())
	}
	return "", copyCapped(w, resp, limit, u.Hostname())
}

func (f *fetcher) send(ctx context.Context, u *url.URL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", accept)
	if f.cfg.APIVersion != "" && u.Hostname() == f.apiHost {
		req.Header.Set("X-GitHub-Api-Version", f.cfg.APIVersion)
	}
	if f.token != "" && u.Hostname() == f.apiHost {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return nil, newErr(err, "error.request_failed", "host", u.Hostname())
	}
	return resp, nil
}

func (f *fetcher) redirectTarget(from *url.URL, resp *http.Response) (string, error) {
	loc, err := from.Parse(resp.Header.Get("Location"))
	if err != nil || resp.Header.Get("Location") == "" {
		return "", newErr(ErrHTTPStatus, "error.http_status", "status", strconv.Itoa(resp.StatusCode), "host", from.Hostname())
	}
	if err := checkURL(loc, f.cfg.AllowedHosts); err != nil {
		return "", err
	}
	return loc.String(), nil
}

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

// copyCapped copies the body and refuses more than max bytes. It also looks at
// Content-Length first, so an honest oversized answer is refused before any
// byte is stored.
func copyCapped(w io.Writer, resp *http.Response, limit int64, host string) error {
	if resp.ContentLength > limit {
		return newErr(ErrTooLarge, "error.too_large", "limit", strconv.FormatInt(limit, 10))
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return newErr(err, "error.request_failed", "host", host)
	}
	if n > limit {
		return newErr(ErrTooLarge, "error.too_large", "limit", strconv.FormatInt(limit, 10))
	}
	return nil
}
