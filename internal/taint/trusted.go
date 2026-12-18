package taint

import (
	"fmt"
	"net/netip"
	"strings"
)

// Shortest prefixes a trusted network may have. A wider one would trust a
// large part of the internet, which the setting is not for.
const (
	minTrustedBitsV4 = 8
	minTrustedBitsV6 = 16
	// minWildcardLabels is the number of labels a "*.domain" pattern needs
	// after the star, so "*.dev" or "*.com" cannot trust a whole top level
	// domain.
	minWildcardLabels = 2
)

// HostSet is the person's list of trusted hosts: their own servers, from
// which a fetch brings no foreign content into a session. The zero value
// trusts nothing.
type HostSet struct {
	exact    map[string]bool
	suffixes []string
	prefixes []netip.Prefix
}

// NewHostSet parses patterns: a host name (git.example.org), a wildcard
// that trusts every subdomain but not the domain itself (*.example.org), an
// IP address or a CIDR network (10.66.66.0/24). It rejects patterns that
// would trust too much, such as "*", "*.com" or 0.0.0.0/0, and anything
// that is no host, so a typo cannot silently widen the trust.
func NewHostSet(patterns []string) (HostSet, error) {
	s := HostSet{exact: map[string]bool{}}
	for _, raw := range patterns {
		p := strings.ToLower(strings.TrimSpace(raw))
		if err := s.add(p); err != nil {
			return HostSet{}, fmt.Errorf("trusted host %q: %w", raw, err)
		}
	}
	return s, nil
}

func (s *HostSet) add(p string) error {
	if strings.Contains(p, "/") {
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			return fmt.Errorf("not a CIDR network")
		}
		min := minTrustedBitsV4
		if prefix.Addr().Is6() && !prefix.Addr().Is4In6() {
			min = minTrustedBitsV6
		}
		if prefix.Bits() < min {
			return fmt.Errorf("network wider than /%d", min)
		}
		s.prefixes = append(s.prefixes, prefix.Masked())
		return nil
	}
	if addr, err := netip.ParseAddr(p); err == nil {
		s.prefixes = append(s.prefixes, netip.PrefixFrom(addr, addr.BitLen()))
		return nil
	}
	if rest, ok := strings.CutPrefix(p, "*."); ok {
		if !hostName(rest) || strings.Count(rest, ".")+1 < minWildcardLabels {
			return fmt.Errorf("a wildcard needs a domain of at least %d labels", minWildcardLabels)
		}
		s.suffixes = append(s.suffixes, "."+rest)
		return nil
	}
	if !hostName(p) {
		return fmt.Errorf("not a host name, IP address or CIDR network")
	}
	s.exact[p] = true
	return nil
}

// hostName reports whether s is a plausible DNS name: labels of letters,
// digits and hyphens, no label empty or starting or ending with a hyphen.
func hostName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			c := label[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	return true
}

// Empty reports whether the set trusts nothing.
func (s HostSet) Empty() bool {
	return len(s.exact) == 0 && len(s.suffixes) == 0 && len(s.prefixes) == 0
}

// Contains reports whether host, lower case as urlHost returns it, is trusted.
func (s HostSet) Contains(host string) bool {
	if s.Empty() || host == "" {
		return false
	}
	if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		addr = addr.Unmap()
		for _, p := range s.prefixes {
			if p.Contains(addr) {
				return true
			}
		}
		return false
	}
	if s.exact[host] {
		return true
	}
	for _, suf := range s.suffixes {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	return false
}

// ContainsURL reports whether the host of a URL is trusted. A value without
// a host, such as a path, is not.
func (s HostSet) ContainsURL(raw string) bool {
	h, ok := urlHost(raw)
	return ok && s.Contains(h)
}

// containsAll reports whether every host is trusted, and there is at least one.
func (s HostSet) containsAll(hosts []string) bool {
	if len(hosts) == 0 {
		return false
	}
	for _, h := range hosts {
		if !s.Contains(h) {
			return false
		}
	}
	return true
}
