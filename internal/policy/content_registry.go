package policy

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

// registryAnalyzer reads the files that tell a package manager where to fetch
// from (.npmrc, pip.conf, uv.toml and kin). A registry or index that is no
// known registry asks, one without encryption, a bare IP address or a
// temporary directory denies: an agent that points the package manager there
// controls every later install.
//
// The files have several syntaxes (INI, TOML, YAML, the line format of npm),
// and a fragment of one has no document around it, so the analyser reads lines:
// a key from the configured set, then a value that holds URLs or hosts. A
// bare URL on an indented line continues the value above it, the way pip
// writes a list.
type registryAnalyzer struct {
	keys         map[string]struct{}
	hosts        []string
	urls         []string
	loopback     []string
	insecure     map[string]struct{}
	temps        []string
	maxFindings  int
	tlsOff       []*regexp.Regexp
	keyLine, url *regexp.Regexp
}

func buildRegistryAnalyzer(cfg *ContentCfg, d *deps) (contentAnalyzer, error) {
	rc := cfg.Registry
	if len(rc.Keys) == 0 {
		return nil, errors.New("registry keys are empty")
	}
	a := &registryAnalyzer{keys: map[string]struct{}{}, insecure: map[string]struct{}{}, maxFindings: cfg.MaxFindings}
	for _, k := range rc.Keys {
		a.keys[normalizeKey(k)] = struct{}{}
	}
	for _, s := range rc.InsecureSchemes {
		a.insecure[strings.ToLower(s)] = struct{}{}
	}
	for _, f := range []struct {
		dst *[]string
		src []string
	}{{&a.hosts, rc.AcceptedHosts}, {&a.urls, rc.AcceptedURLs}, {&a.loopback, rc.LoopbackHosts}} {
		l, err := d.expand(f.src)
		if err != nil {
			return nil, err
		}
		*f.dst = l
	}
	for _, p := range rc.TLSOff {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("registry tls_off pattern %q: %w", p, err)
		}
		a.tlsOff = append(a.tlsOff, re)
	}
	a.temps = append(append([]string(nil), d.targets.temps...), d.targets.tempVars...)
	a.keyLine = regexp.MustCompile(`^"?(@?[\w.\-]+(?::[\w.\-]+)?)"?\s*(?:=|:|\s)\s*(.*)$`)
	a.url = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://[^\s"',}\]]+`)
	return a, nil
}

// normalizeKey lower-cases a key and reads "_" as "-", as pip does.
func normalizeKey(k string) string { return strings.ToLower(strings.ReplaceAll(k, "_", "-")) }

// optionKey reads the option of a requirements file (--extra-index-url, -i)
// like the key of a setting: without its leading dashes.
func optionKey(k string) string { return strings.TrimLeft(k, "-") }

// Check implements [contentAnalyzer].
func (a *registryAnalyzer) Check() string { return checkRegistryFile }

// Analyze implements [contentAnalyzer]. Lines that the old text has too are
// not new and stay out.
func (a *registryAnalyzer) Analyze(in contentText) contentResult {
	if strings.ContainsRune(in.text, 0) {
		return contentResult{Findings: []contentFinding{{Check: checkRegistryFile, Verdict: Ask, Class: classUnparseable, Subject: "registry file"}}}
	}
	old := map[string]struct{}{}
	for _, l := range strings.Split(in.old, "\n") {
		old[strings.TrimSpace(l)] = struct{}{}
	}
	var res contentResult
	seen := map[contentFinding]struct{}{}
	continued := false
	for _, line := range strings.Split(in.text, "\n") {
		t := strings.TrimSpace(line)
		var tokens []registryToken
		tokens, continued = a.lineValues(t, strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"), continued)
		if _, same := old[t]; same {
			continue
		}
		if a.certCheckOff(t) && len(res.Findings) < a.maxFindings {
			res.Findings = append(res.Findings, finding(Ask, classTLSOff, "certificate check"))
		}
		for _, tok := range tokens {
			f, ok := a.classify(tok.value, tok.key)
			if _, dup := seen[f]; ok && !dup && len(res.Findings) < a.maxFindings {
				seen[f] = struct{}{}
				res.Findings = append(res.Findings, f)
			}
		}
	}
	return res
}

// certCheckOff says whether a line turns off the certificate check.
func (a *registryAnalyzer) certCheckOff(line string) bool {
	for _, re := range a.tlsOff {
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

// registryToken is one value of a registry setting with the key it came from.
type registryToken struct{ key, value string }

// lineValues returns the values that a line sets. continued says that the
// line above was a registry key with no value, so an indented line is a value.
func (a *registryAnalyzer) lineValues(t string, indented, continued bool) (out []registryToken, next bool) {
	if t == "" || t[0] == '#' || t[0] == ';' {
		return nil, continued
	}
	if a.url.FindString(t) == t {
		return []registryToken{{key: "url", value: t}}, false
	}
	m := a.keyLine.FindStringSubmatch(t)
	if m == nil || !a.registryKey(m[1]) {
		if indented && continued {
			return a.values("url", t), true
		}
		return nil, false
	}
	return a.values(m[1], m[2]), strings.TrimSpace(m[2]) == ""
}

// registryKey says whether a key names a registry. A key that starts with "@"
// and has no setting name is a scope of bun, whose value is a registry.
func (a *registryAnalyzer) registryKey(k string) bool {
	if i := strings.LastIndexByte(k, ':'); i >= 0 {
		k = k[i+1:]
	} else if strings.HasPrefix(k, "@") {
		return true
	}
	_, ok := a.keys[normalizeKey(optionKey(k))]
	return ok
}

// values splits the value of a setting into the URLs and hosts it holds,
// without a trailing comment.
func (a *registryAnalyzer) values(key, v string) []registryToken {
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	var out []registryToken
	if urls := a.url.FindAllString(v, -1); len(urls) > 0 {
		for _, u := range urls {
			out = append(out, registryToken{key, u})
		}
		return out
	}
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(" \t,{}[]\"'=", r) }) {
		out = append(out, registryToken{key, f})
	}
	return out
}

// registryAddr is a value split into its parts. A value without a scheme that
// starts like a path has a path and no host.
type registryAddr struct{ scheme, host, path string }

// classify judges one value. It reports the host or the key as subject and
// never the value, which may carry a password.
func (a *registryAnalyzer) classify(val, key string) (contentFinding, bool) {
	addr, ok := a.parse(val)
	switch {
	case !ok:
		return finding(Ask, classUnknownHost, key), true
	case addr.scheme == "file" || addr.scheme == "" && addr.host == "":
		if a.temp(addr.path) {
			return finding(Deny, classTempDir, key), true
		}
		return contentFinding{}, false
	}
	return a.classifyHost(val, addr)
}

func finding(v Verdict, class, subject string) contentFinding {
	return contentFinding{Check: checkRegistryFile, Verdict: v, Class: class, Subject: subject}
}

// classifyHost judges the host of a value: a scheme without encryption and a
// bare IP address deny unless the host is on the own machine, a known registry
// passes, any other host asks.
func (a *registryAnalyzer) classifyHost(val string, addr registryAddr) (contentFinding, bool) {
	_, insecure := a.insecure[addr.scheme]
	_, isIP := ipOf(addr.host)
	local := anyWild(a.loopback, addr.host)
	switch {
	case insecure && !local:
		return finding(Deny, classInsecure, addr.host), true
	case isIP && !local:
		return finding(Deny, classRawIP, addr.host), true
	case a.accepted(val, addr.host):
		return contentFinding{}, false
	}
	return finding(Ask, classUnknownHost, addr.host), true
}

// parse splits a value. A value that cannot be read (a variable, a broken URL)
// is not ok.
func (a *registryAnalyzer) parse(val string) (registryAddr, bool) {
	if strings.ContainsAny(val, "$%`") {
		return registryAddr{}, false
	}
	if strings.Contains(val, "://") {
		u, err := url.Parse(val)
		if err != nil {
			return registryAddr{}, false
		}
		// "sparse+https" and "git+ssh" name the transport after the "+".
		scheme := strings.ToLower(u.Scheme)
		scheme = scheme[strings.LastIndexByte(scheme, '+')+1:]
		addr := registryAddr{scheme: scheme, host: normalizeHost(u.Hostname()), path: u.Path}
		return addr, addr.scheme == "file" || addr.host != ""
	}
	if strings.HasPrefix(val, "/") || strings.HasPrefix(val, ".") || strings.HasPrefix(val, "~") {
		return registryAddr{path: val}, true
	}
	h, isHost := hostPart(val)
	return registryAddr{host: h}, isHost
}

func ipOf(host string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(host)
	return ip, err == nil
}

// accepted says whether the host is a known registry or below one, or the
// whole value matches a known URL pattern.
func (a *registryAnalyzer) accepted(val, host string) bool {
	for _, h := range a.hosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return anyWild(a.urls, val)
}

// temp says whether a path lies in a temporary directory.
func (a *registryAnalyzer) temp(p string) bool {
	for _, t := range a.temps {
		t = strings.TrimSuffix(t, "/")
		if p == t || strings.HasPrefix(p, t+"/") {
			return true
		}
	}
	return false
}
