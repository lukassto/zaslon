package provenance

import (
	"net/netip"
	"strings"
)

// Extractor finds candidate values in text.
type Extractor struct {
	cfg  Config
	p    *patterns
	exts map[string]bool
	sep  *strings.Replacer
}

// NewExtractor compiles the patterns of cfg.
func NewExtractor(cfg Config) (*Extractor, error) {
	p, err := compile(cfg)
	if err != nil {
		return nil, err
	}
	x := &Extractor{cfg: cfg, p: p, exts: map[string]bool{}}
	var pairs []string
	for _, s := range cfg.Separators {
		pairs = append(pairs, s, "\x00")
	}
	x.sep = strings.NewReplacer(pairs...)
	for _, e := range cfg.FileExtensions {
		x.exts[e] = true
	}
	return x, nil
}

// collector gathers distinct values up to a limit.
type collector struct {
	out  []Value
	seen map[Value]bool
	max  int
}

func (c *collector) add(k Kind, text string) {
	v := Value{k, text}
	if len(c.out) >= c.max || c.seen[v] {
		return
	}
	c.seen[v] = true
	c.out = append(c.out, v)
}

// Extract returns the candidate values of text, in order of discovery.
func (x *Extractor) Extract(text string) []Value {
	if len(text) > x.cfg.Limits.MaxText {
		text = text[:x.cfg.Limits.MaxText]
	}
	c := &collector{seen: map[Value]bool{}, max: x.cfg.Limits.MaxValues}
	if strings.Contains(text, "://") {
		x.urls(text, c)
	}
	if strings.Contains(text, "@") {
		x.emails(text, c)
	}
	for _, m := range x.p.startup.FindAllStringSubmatch(text, -1) {
		c.add(KindPath, m[1])
	}
	for _, seg := range strings.Split(x.sep.Replace(text), "\x00") {
		x.segment(trimPrompt(seg), c)
	}
	return c.out
}

// ExtractLeaves is Extract for the string fields of a tool input. A field that
// is a bare host name (an MCP argument) counts as well, because it has no
// command around it that would name the context.
func (x *Extractor) ExtractLeaves(leaves []string) []Value {
	c := &collector{seen: map[Value]bool{}, max: x.cfg.Limits.MaxValues}
	for _, v := range x.Extract(strings.Join(leaves, "\n")) {
		c.add(v.Kind, v.Text)
	}
	for _, l := range leaves {
		if t := strings.TrimSpace(l); len(t) <= x.cfg.Limits.MaxValue {
			x.bareHost(t, c)
		}
	}
	return c.out
}

func trimPrompt(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"$ ", "> ", "# "} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimSpace(s)
}

func (x *Extractor) urls(text string, c *collector) {
	for _, m := range x.p.url.FindAllString(text, -1) {
		m = strings.TrimRight(m, ".,;:!?'\")")
		scheme, rest, ok := strings.Cut(m, "://")
		if !ok || len(m) < x.cfg.Thresholds.URL || len(m) > x.cfg.Limits.MaxValue {
			continue
		}
		host := hostOf(rest)
		if !x.interesting(host) {
			continue
		}
		c.add(KindURL, strings.ToLower(scheme)+"://"+host+rest[len(hostPart(rest)):])
		x.addHost(host, c)
	}
}

// hostPart is the authority of the text after the scheme.
func hostPart(rest string) string {
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		return rest[:i]
	}
	return rest
}

// hostOf returns the lower case host of the text after the scheme, without
// user information and port.
func hostOf(rest string) string {
	h := hostPart(rest)
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	if strings.HasPrefix(h, "[") {
		if i := strings.Index(h, "]"); i > 0 {
			return strings.ToLower(h[1:i])
		}
	}
	if i := strings.Index(h, ":"); i >= 0 {
		h = h[:i]
	}
	return strings.ToLower(h)
}

// interesting is false for hosts that are the machine itself, too short or well known.
func (x *Extractor) interesting(host string) bool {
	if len(host) < x.cfg.Thresholds.Host {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return !a.IsLoopback() && !a.IsPrivate() && !a.IsUnspecified() && !a.IsLinkLocalMulticast()
	}
	for _, w := range x.cfg.WellKnownHosts {
		if host == w || strings.HasSuffix(host, "."+w) {
			return false
		}
	}
	return true
}

func (x *Extractor) addHost(host string, c *collector) {
	if !x.interesting(host) {
		return
	}
	if _, err := netip.ParseAddr(host); err == nil {
		c.add(KindIP, host)
		return
	}
	c.add(KindHost, host)
}

func (x *Extractor) emails(text string, c *collector) {
	for _, m := range x.p.email.FindAllString(text, -1) {
		m = strings.ToLower(strings.TrimRight(m, ".,;:"))
		_, domain, _ := strings.Cut(m, "@")
		tld := domain[strings.LastIndex(domain, ".")+1:]
		if len(m) >= x.cfg.Thresholds.Email && len(m) <= x.cfg.Limits.MaxValue && alpha(tld) && x.interesting(domain) {
			c.add(KindEmail, m)
		}
	}
}

// segment looks at one command-sized piece of text.
func (x *Extractor) segment(seg string, c *collector) {
	if seg == "" {
		return
	}
	if len(seg) > x.cfg.Limits.MaxValue*8 {
		return // not a command line, and the patterns below would only be slow on it
	}
	if cmd := commandText(seg); len(cmd) <= x.cfg.Limits.MaxValue && len(cmd) >= x.cfg.Thresholds.Command && x.p.cmdStart.MatchString(cmd) {
		c.add(KindCommand, strings.Join(strings.Fields(cmd), " "))
	}
	if !strings.ContainsRune(seg, ' ') {
		return
	}
	if loc := x.p.netCmd.FindStringIndex(seg); loc != nil {
		for _, tok := range strings.Fields(seg[loc[0]:]) {
			x.bareHost(tok, c)
		}
	}
	if loc := x.p.install.FindStringIndex(seg); loc != nil {
		x.packages(seg[loc[1]:], c)
	}
}

// bareHost adds a host written without a scheme, such as "evil.example/x".
func (x *Extractor) bareHost(tok string, c *collector) {
	tok = strings.Trim(tok, "\"'()<>,;`")
	if i := strings.LastIndex(tok, "@"); i >= 0 && !strings.Contains(tok, "/") {
		return // an e-mail address or a scp user, the e-mail pass handles the first
	}
	if strings.Contains(tok, "://") || !x.p.hostLike.MatchString(tok) {
		return
	}
	host := hostOf(tok)
	if last := host[strings.LastIndex(host, ".")+1:]; x.exts[last] && !x.p.ipv4.MatchString(host) {
		return
	}
	if !x.interesting(host) {
		return
	}
	x.addHost(host, c)
	if rest := tok[len(hostPart(tok)):]; len(rest) > 1 || strings.Contains(hostPart(tok), ":") {
		c.add(KindURL, host+rest)
	}
}

// packages adds the names that follow an install verb, up to the end of the
// command (a pipe, a redirect or a new command).
func (x *Extractor) packages(rest string, c *collector) {
	for _, tok := range strings.Fields(rest) {
		if strings.ContainsAny(tok[:1], "|&><") {
			return
		}
		if strings.HasPrefix(tok, "-") {
			continue
		}
		if name, ok := x.packageName(tok); ok {
			c.add(KindPackage, name)
		}
	}
}

func (x *Extractor) packageName(tok string) (string, bool) {
	tok = strings.Trim(tok, "\"'`")
	if i := strings.IndexAny(tok[min(1, len(tok)):], "=<>~:"); i >= 0 { // version or tag
		tok = tok[:i+1]
	}
	if i := strings.LastIndex(tok, "@"); i > 0 {
		tok = tok[:i]
	}
	tok = strings.ToLower(tok)
	if len(tok) < x.cfg.Thresholds.Package || len(tok) > x.cfg.Limits.MaxValue ||
		strings.HasPrefix(tok, ".") || strings.HasPrefix(tok, "/") || !x.p.pkg.MatchString(tok) {
		return "", false
	}
	return tok, true
}

// alpha reports whether s is two or more ASCII letters, which a top level
// domain is and a version number ("1.0.0") is not.
func alpha(s string) bool {
	if len(s) < 2 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}

// labelLen is how far into a line a "Label: " may end, as in "Setup: curl x".
const labelLen = 24

// commandText drops a short label before a colon, which pages put in front of
// the command they show.
func commandText(seg string) string {
	if i := strings.Index(seg, ": "); i >= 0 && i < labelLen {
		return strings.TrimSpace(seg[i+2:])
	}
	return seg
}
