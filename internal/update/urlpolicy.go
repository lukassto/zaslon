package update

import (
	"net/url"
	"slices"
	"strings"
)

// hostAllowed compares host names case-insensitively, as DNS does.
func hostAllowed(allowed []string, host string) bool {
	return slices.ContainsFunc(allowed, func(a string) bool { return strings.EqualFold(a, host) })
}

// checkURL enforces TLS and the host allow list. It runs on the first URL and
// on every redirect target, so a download can never leave the allowed hosts or
// fall back to plain HTTP.
func checkURL(u *url.URL, allowed []string) error {
	if u.Scheme != schemeHTTPS {
		return newErr(ErrInsecureURL, "error.insecure_url", "url", redact(u))
	}
	if u.User != nil || !hostAllowed(allowed, u.Hostname()) {
		return newErr(ErrHostNotAllowed, "error.host_not_allowed", "host", u.Hostname())
	}
	return nil
}

// redact drops user info and query from a URL before it is shown.
func redact(u *url.URL) string {
	c := *u
	c.User, c.RawQuery, c.Fragment = nil, "", ""
	return c.String()
}
