package update

import (
	"crypto/tls"
	"net/http"
)

// NewHTTPClient builds the client the CLI passes in. It speaks TLS 1.2 or
// newer, has a hard timeout and never follows redirects, because the fetcher
// checks every hop itself. rt may be nil for the default transport; tests pass
// the transport of an httptest TLS server.
func NewHTTPClient(cfg Config, rt http.RoundTripper) *http.Client {
	if rt == nil {
		rt = &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:   cfg.Timeouts.Request,
			ResponseHeaderTimeout: cfg.Timeouts.Request,
		}
	}
	return &http.Client{
		Transport: rt,
		Timeout:   cfg.Timeouts.Download,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
