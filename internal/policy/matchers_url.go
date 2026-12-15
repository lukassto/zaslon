package policy

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

// hostClassPublicIP names the host class of a raw IP address that is not
// loopback, private, link-local, unspecified or multicast.
const hostClassPublicIP = "public_ip"

// hostClassMatcher requires that some host of the unit is in one of the classes.
type hostClassMatcher struct {
	publicIP bool
	bare     bool
}

func (h hostClassMatcher) match(m *matchCtx) bool {
	for _, host := range m.u.hosts(h.bare, m.operands()) {
		if h.publicIP && isPublicIP(host) {
			m.factHost = host
			return true
		}
	}
	return false
}

// cgnat is the shared address space of carrier-grade NAT, which VPNs such as
// Tailscale use. It is not routed on the internet, so it counts as private.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// isPublicIP reports whether host is an IP literal that a request would send
// over the internet. A name is never one: the question is about hosts that
// have no name to judge. The cloud metadata address is link-local and has its
// own rule.
func isPublicIP(host string) bool {
	// The numeric spellings that a client resolves to an IPv4 address (decimal,
	// hexadecimal, octal, mixed, IPv4-mapped IPv6) are normalised first, so the
	// check does not depend on the caller having done it.
	a, err := netip.ParseAddr(normalizeHost(host))
	if err != nil {
		return false
	}
	a = a.Unmap().WithZone("")
	switch {
	case a.Is4() && a.As4()[0] == 0:
		return false // "this network", where a bare number such as a port lands
	case a.IsLoopback(), a.IsPrivate(), a.IsLinkLocalUnicast(), a.IsUnspecified(), a.IsMulticast(), a.IsInterfaceLocalMulticast():
		return false
	}
	return !cgnat.Contains(a)
}

// urlPieceMatcher requires a URL among the operands or arguments of the unit
// with a path segment or a query value that is a long run of encoded-looking
// text: the shape of a payload packed into a URL.
type urlPieceMatcher struct{ minLen int }

func (u urlPieceMatcher) match(m *matchCtx) bool {
	for _, tok := range m.urlTokens() {
		if piece, ok := encodedPiece(tok, u.minLen); ok {
			m.factArg = strconv.Itoa(len(piece)) + " characters" // never the text: it may be the secret
			return true
		}
	}
	return false
}

// urlTokens lists the words of the unit that are URLs with a scheme, or the
// URL of a fetch tool.
func (m *matchCtx) urlTokens() []string {
	if m.u.kind == unitURL {
		return []string{m.u.url}
	}
	if m.u.cmd == nil {
		return nil
	}
	var out []string
	for _, a := range m.u.cmd.Args {
		if strings.Contains(a, "://") {
			out = append(out, a)
		}
	}
	return out
}

// maxURLBytes bounds the URL text the piece check parses.
const maxURLBytes = 8192

// encodedPiece returns the first path segment or query value of tok that is
// encoded-looking and at least minLen bytes long.
func encodedPiece(tok string, minLen int) (string, bool) {
	if len(tok) > maxURLBytes || len(tok) < minLen {
		return "", false
	}
	u, err := url.Parse(tok)
	if err != nil {
		return "", false
	}
	for _, seg := range pathPieces(u.EscapedPath()) {
		if encodedLooking(seg, minLen) {
			return seg, true
		}
	}
	for _, pair := range strings.FieldsFunc(u.RawQuery, func(r rune) bool { return r == '&' || r == ';' }) {
		_, v, _ := strings.Cut(pair, "=")
		if encodedLooking(v, minLen) {
			return v, true
		}
	}
	return "", false
}

// pathPieces splits an escaped path at slashes and at their percent-encoded
// forms, which separate a path like a literal slash does. A host such as
// GitLab names a project by its path in one segment (`group%2Fsub%2Fproject`),
// which is no payload.
func pathPieces(escaped string) []string {
	r := strings.NewReplacer("%2F", "/", "%2f", "/", "%5C", "/", "%5c", "/")
	return strings.Split(r.Replace(escaped), "/")
}

// encodedLooking reports a piece of at least minLen bytes that is made only
// of base64, base64url and percent-encoding characters and mixes letters of
// both cases or digits and letters in a way that a word or a slug does not:
// it holds a digit and an upper case letter and at least one letter that is
// not a hex digit, so a hash, a UUID and a hyphenated title stay quiet.
func encodedLooking(s string, minLen int) bool {
	if len(s) < minLen {
		return false
	}
	var digit, upper, nonHex bool
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digit = true
		case c >= 'A' && c <= 'Z':
			upper = true
			nonHex = nonHex || c > 'F'
		case c >= 'a' && c <= 'z':
			nonHex = nonHex || c > 'f'
		case c == '+' || c == '/' || c == '=' || c == '_' || c == '-' || c == '%' || c == '~':
		default:
			return false
		}
	}
	return digit && upper && nonHex
}
