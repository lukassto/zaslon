package notifysend

import (
	"bytes"
	"context"
	"crypto/tls"
	_ "embed" // send.yml is part of the binary.
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/notify"
)

//go:embed send.yml
var sendYAML []byte

// Config is the typed form of send.yml.
type Config struct {
	UserAgent        string `yaml:"user_agent"`
	RetryAfterHeader string `yaml:"retry_after_header"`
}

// DefaultConfig returns the embedded settings.
func DefaultConfig() (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(sendYAML))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("notifysend config: %w", err)
	}
	if c.UserAgent == "" || c.RetryAfterHeader == "" {
		return Config{}, errors.New("notifysend config: every value must be set")
	}
	return c, nil
}

// Errors of the transport. Their text is fixed and holds nothing of the request.
var (
	errScheme    = errors.New("notifysend: the address must use https")
	errAddress   = errors.New("notifysend: the address is not valid")
	errAmbiguous = errors.New("notifysend: the request failed after it was sent")
)

// Doer is the part of *http.Client the transport uses.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Transport sends requests over HTTP.
type Transport struct {
	cfg    Config
	client Doer
}

// New returns a transport on the given client. NewClient builds the one the
// binary uses, tests pass a client with a fake round tripper.
func New(cfg Config, client Doer) Transport { return Transport{cfg: cfg, client: client} }

// NewClient builds an HTTP client that requires TLS 1.2, honours the proxy
// settings of the environment and never follows a redirect. rt may be nil.
func NewClient(rt http.RoundTripper) *http.Client {
	if rt == nil {
		rt = &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			ForceAttemptHTTP2: true,
			TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		}
	}
	return &http.Client{
		Transport:     rt,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Do implements [notify.Transport].
func (t Transport) Do(ctx context.Context, r notify.Request) (notify.Response, error) {
	if err := checkAddress(r); err != nil {
		return notify.Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL, bytes.NewReader(r.Body))
	if err != nil {
		return notify.Response{}, errAddress
	}
	for k, v := range r.Header {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", t.cfg.UserAgent)
	resp, err := t.client.Do(req)
	if err != nil {
		return notify.Response{}, classifyError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return notify.Response{Status: resp.StatusCode, RetryAfter: retryAfter(resp.Header.Get(t.cfg.RetryAfterHeader))}, nil
}

// checkAddress refuses an address that is not https, unless it is plain http
// to this machine or the request allows it, and one with user information.
func checkAddress(r notify.Request) error {
	u, err := url.Parse(r.URL)
	if err != nil || u.Host == "" || u.User != nil {
		return errAddress
	}
	plainOK := u.Scheme == "http" && (r.AllowHTTP || notify.IsLoopbackHost(u.Hostname()))
	if u.Scheme != "https" && !plainOK {
		return errScheme
	}
	return nil
}

// classifyError drops the text of a client error, which quotes the address. A
// failure to connect means nothing was written, so it matches
// [notify.ErrNotSent]. Anything later is ambiguous.
func classifyError(err error) error {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return notify.ErrNotSent
	}
	return errAmbiguous
}

// retryAfter reads the number of seconds of a Retry-After header. A date, a
// negative number or garbage gives zero.
func retryAfter(v string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 || n > math.MaxInt32 {
		return 0
	}
	return time.Duration(n) * time.Second
}
