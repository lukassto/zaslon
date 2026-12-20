package taint

import (
	"net/netip"
	"strings"
)

// Kinds of a trusted host pattern, the values of [PatternInfo.Type].
const (
	PatternIP       = "ip"
	PatternCIDR     = "cidr"
	PatternHost     = "host"
	PatternWildcard = "wildcard"
)

// PatternInfo describes one trusted host pattern for a person who reviews
// it: what kind it is and how much it covers.
type PatternInfo struct {
	// Canonical is the pattern as the list stores it: trimmed and lower case.
	Canonical string
	// Type is one of the Pattern constants.
	Type string
	// Addresses counts the addresses of an IPv4 network, or of one address. It
	// is zero for an IPv6 network, whose size is not worth a number.
	Addresses uint64
	// First and Last bound an IPv4 network.
	First, Last string
	// Domain is the domain of a wildcard, without the star.
	Domain string
}

// DescribePattern validates raw with the rules of [NewHostSet] and describes
// it. The error is the refusal that NewHostSet gives, so the dashboard and
// the hook can never disagree about what a valid pattern is.
func DescribePattern(raw string) (PatternInfo, error) {
	if _, err := NewHostSet([]string{raw}); err != nil {
		return PatternInfo{}, err
	}
	p := strings.ToLower(strings.TrimSpace(raw))
	info := PatternInfo{Canonical: p, Type: PatternHost}
	switch {
	case strings.Contains(p, "/"):
		prefix, _ := netip.ParsePrefix(p)
		info.Type = PatternCIDR
		// The hook masks the host bits, so the canonical form does too: what
		// the person confirms is then what the guard matches.
		info.Canonical = prefix.Masked().String()
		fillRange(&info, prefix.Masked())
	case isAddr(p):
		addr, _ := netip.ParseAddr(p)
		info.Type = PatternIP
		info.Canonical = addr.String()
		fillRange(&info, netip.PrefixFrom(addr, addr.BitLen()))
	case strings.HasPrefix(p, "*."):
		info.Type, info.Domain = PatternWildcard, p[2:]
	}
	return info, nil
}

func isAddr(p string) bool {
	_, err := netip.ParseAddr(p)
	return err == nil
}

// fillRange sets the address count and the bounds of an IPv4 prefix.
func fillRange(info *PatternInfo, p netip.Prefix) {
	addr := p.Addr().Unmap()
	if !addr.Is4() {
		return
	}
	bits := p.Bits()
	if p.Addr().Is4In6() {
		bits -= 96
	}
	size := uint64(1) << (32 - bits)
	info.Addresses = size
	first := addr.As4()
	n := uint64(first[0])<<24 | uint64(first[1])<<16 | uint64(first[2])<<8 | uint64(first[3])
	last := n + size - 1
	info.First = addr.String()
	info.Last = netip.AddrFrom4([4]byte{byte(last >> 24 & 0xff), byte(last >> 16 & 0xff), byte(last >> 8 & 0xff), byte(last & 0xff)}).String()
}

// Covering returns the pattern of existing that already trusts everything
// that p trusts, or "" when there is none. A pattern equal to p does not
// count: that is a duplicate, which the caller checks first. Unparseable
// entries are skipped, since the hook would drop the whole list anyway.
func Covering(existing []string, p PatternInfo) string {
	for _, raw := range existing {
		e, err := DescribePattern(raw)
		if err != nil || e.Canonical == p.Canonical {
			continue
		}
		if covers(e, p) {
			return e.Canonical
		}
	}
	return ""
}

func covers(e, p PatternInfo) bool {
	switch e.Type {
	case PatternWildcard:
		switch p.Type {
		case PatternHost:
			return strings.HasSuffix(p.Canonical, "."+e.Domain)
		case PatternWildcard:
			return strings.HasSuffix(p.Domain, "."+e.Domain)
		}
	case PatternIP, PatternCIDR:
		if p.Type != PatternIP && p.Type != PatternCIDR {
			return false
		}
		ep, pp := prefixOf(e.Canonical), prefixOf(p.Canonical)
		return ep.Bits() <= pp.Bits() && ep.Contains(pp.Addr())
	}
	return false
}

// prefixOf parses an IP or CIDR pattern that DescribePattern accepted.
func prefixOf(canonical string) netip.Prefix {
	if pr, err := netip.ParsePrefix(canonical); err == nil {
		return pr.Masked()
	}
	addr, _ := netip.ParseAddr(canonical)
	return netip.PrefixFrom(addr, addr.BitLen())
}

// TrustedUse returns the patterns of trusted that made a command pass
// untainted: for each invocation whose URL arguments all point at trusted
// hosts, the pattern of each host. It reports uses only, never changes a
// verdict, so a bug here cannot weaken the guard.
func TrustedUse(cmds []Invocation, trusted HostSet) []string {
	if trusted.Empty() {
		return nil
	}
	c, err := defaultClassifier()
	if err != nil {
		return nil
	}
	var out []string
	for _, cmd := range cmds {
		hosts, _ := c.bash.urlHosts(cmd.Args)
		if !trusted.containsAll(hosts) {
			continue
		}
		for _, h := range hosts {
			if pat, ok := trusted.Match(h); ok {
				out = append(out, pat)
			}
		}
	}
	return out
}

// TrustedURLUse returns the pattern that trusted the host of a URL, if any.
func TrustedURLUse(raw string, trusted HostSet) (string, bool) {
	h, ok := urlHost(raw)
	if !ok {
		return "", false
	}
	return trusted.Match(h)
}
