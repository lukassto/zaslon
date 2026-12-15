package policy

import (
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// hostOf extracts the host a token talks to. A token with a scheme is parsed
// as a URL, "user@host:path" is an scp style target, and with bare set any
// token that looks like "host", "host:port" or "host/path" counts.
func hostOf(tok string, bare bool) (string, bool) {
	if tok == "" || tok[0] == '-' || len(tok) > 2048 {
		return "", false
	}
	if i := strings.Index(tok, "://"); i > 0 {
		u, err := url.Parse(tok)
		if err != nil || u.Hostname() == "" {
			return "", false
		}
		return normalizeHost(u.Hostname()), true
	}
	if at := strings.IndexByte(tok, '@'); at > 0 && plainUser(tok[:at]) {
		return hostPart(tok[at+1:])
	}
	if bare {
		return hostPart(tok)
	}
	return "", false
}

// hostPart cuts a path and a port from "host:port/path" and checks the rest
// can be a host name. Pure numbers are ports, not hosts.
func hostPart(s string) (string, bool) {
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "//")
	if strings.HasPrefix(s, "[") {
		if end := strings.IndexByte(s, ']'); end > 0 {
			return normalizeHost(s[1:end]), true
		}
		return "", false
	}
	if strings.Count(s, ":") == 2 && isWord(s[:strings.IndexByte(s, ':')]) {
		s = s[strings.IndexByte(s, ':')+1:]
	}
	if strings.Count(s, ":") == 1 {
		s = s[:strings.IndexByte(s, ':')]
	}
	if s == "" || isPort(s) || strings.ContainsAny(s, " =,;'\"`$(){}") {
		return "", false
	}
	return normalizeHost(s), true
}

func isPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0 && n <= 65535
}

// normalizeHost lower-cases a host and turns the numeric spellings of an
// IPv4 address (decimal, hexadecimal, octal, mixed parts, IPv4-mapped IPv6 in
// the dotted and in the hexadecimal group spelling) into dotted decimal, so a
// metadata address or a public address cannot hide behind them.
func normalizeHost(h string) string {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if a, err := netip.ParseAddr(h); err == nil && a.Is4In6() {
		// ::ffff:203.0.113.5 and ::ffff:cb00:7105 are the IPv4 address.
		h = a.Unmap().String()
	}
	if v4, ok := parseLooseIPv4(h); ok {
		return v4
	}
	return h
}

func parseLooseIPv4(h string) (string, bool) {
	parts := strings.Split(h, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return "", false
	}
	nums := make([]uint64, len(parts))
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 0, 32)
		if err != nil {
			return "", false
		}
		nums[i] = n
	}
	var v uint64
	for i, n := range nums[:len(nums)-1] {
		if n > 255 {
			return "", false
		}
		v |= n << (8 * (3 - uint(i)))
	}
	last := nums[len(nums)-1]
	if last >= 1<<(8*(4-uint(len(nums)-1))) {
		return "", false
	}
	v |= last
	return strconv.Itoa(int(v>>24)) + "." + strconv.Itoa(int(v>>16&255)) + "." + strconv.Itoa(int(v>>8&255)) + "." + strconv.Itoa(int(v&255)), true
}

// plainUser reports whether s can be the user part of user@host.
func plainUser(s string) bool { return isWord(s) }

// isWord reports whether s is a non-empty run of letters, digits, dots,
// dashes and underscores.
func isWord(s string) bool {
	return s != "" && strings.IndexFunc(s, func(r rune) bool { return !wordRune(r) }) < 0
}

func wordRune(r rune) bool {
	return r == '.' || r == '-' || r == '_' || unicode.IsLetter(r) && r < unicode.MaxASCII || unicode.IsDigit(r) && r < unicode.MaxASCII
}
