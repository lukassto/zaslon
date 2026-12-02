package mcp

import (
	"net/netip"
	"path"
	"strings"
	"unicode"
)

// Rule ids of the install and config checks.
const (
	RuleServerInstall   = "mcp.server-install"
	RuleConfigEdit      = "mcp.config-edit"
	RuleUntrustedSource = "mcp.untrusted-source"
)

// Codes of what a [Finding] saw. They are audit reason codes, not prose.
const (
	CodeInstall     = "install"
	CodeConfigEdit  = "config-edit"
	CodeTempDir     = "temp-dir"
	CodeInsecureURL = "insecure-url"
	CodeRawIP       = "raw-ip"
	CodeNonRegistry = "non-registry"
)

// Finding is what the install checks found. The zero value means nothing.
type Finding struct {
	Verdict Verdict
	Rule    string
	Code    string
}

// Found reports whether there is a finding.
func (f Finding) Found() bool { return f.Verdict != "" }

func (f Finding) or(o Finding) Finding {
	switch {
	case !o.Found():
		return f
	case !f.Found(), o.Verdict.rank() > f.Verdict.rank(), f.Code == CodeInstall && o.Verdict.rank() == f.Verdict.rank():
		return o // on a tie the more specific finding is the better explanation
	}
	return f
}

// Invocation is one command of a shell line: its resolved name and arguments.
type Invocation struct {
	Name string
	Args []string
}

// InspectCommands looks for MCP installs and for package or image runners that
// point at an untrusted source. `claude mcp add` asks always. A source in a
// temporary directory, an address without TLS (loopback excepted) and a raw IP
// address are denied wherever they appear. A launcher whose source is a host
// that is no registry asks.
func (c *Catalog) InspectCommands(cmds []Invocation) Finding {
	var out Finding
	for _, cmd := range cmds {
		out = out.or(c.inspectOne(cmd))
	}
	return out
}

func (c *Catalog) inspectOne(cmd Invocation) Finding {
	isAdd := c.isAdd(cmd)
	if !isAdd && !contains(c.Install.Launchers, cmd.Name) {
		return Finding{}
	}
	var out Finding
	if isAdd {
		out = Finding{Ask, RuleServerInstall, CodeInstall}
	}
	afterDash := false
	for _, arg := range cmd.Args {
		if arg == "--" {
			afterDash = true
			continue
		}
		launcherArg := !isAdd || afterDash
		out = out.or(c.source(arg, launcherArg))
		if k, v, ok := strings.Cut(arg, "="); ok && v != "" && !strings.Contains(k, "/") {
			out = out.or(c.source(v, launcherArg))
		}
	}
	return out
}

// isAdd reports whether the command is `claude mcp add` or a relative.
func (c *Catalog) isAdd(cmd Invocation) bool {
	cl := c.Install.CLI
	return cmd.Name == cl.Command && len(cmd.Args) >= 2 && cmd.Args[0] == cl.Subcommand && contains(cl.Add, cmd.Args[1])
}

// MightInstall is a cheap test on the text of a command line: false means
// that no command of it can be a launcher or an MCP install, so the line needs
// no analysis.
func (c *Catalog) MightInstall(line string) bool {
	if strings.Contains(line, c.Install.CLI.Subcommand) {
		return true
	}
	for _, l := range c.Install.Launchers {
		if strings.Contains(line, l) {
			return true
		}
	}
	return false
}

// InspectConfigEdit judges the text a Write, Edit or MultiEdit puts into a
// file. An MCP config file always asks. A settings file asks when the text
// mentions MCP servers. Sources are denied as in [Catalog.InspectCommands].
func (c *Catalog) InspectConfigEdit(file, text string) Finding {
	base := path.Base(strings.ReplaceAll(file, `\`, "/"))
	in := c.Install
	var out Finding
	switch {
	case contains(in.ConfigFiles, base):
		out = Finding{Ask, RuleConfigEdit, CodeConfigEdit}
	case contains(in.SettingsFiles, base) && mentionsAny(text, in.SettingsMarkers):
		out = Finding{Ask, RuleConfigEdit, CodeConfigEdit}
	default:
		return Finding{}
	}
	for _, tok := range strings.FieldsFunc(text, isTokenSep) {
		out = out.or(c.source(tok, false))
	}
	return out
}

func isTokenSep(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '"', '\'', ',', '[', ']', '{', '}', '`':
		return true
	}
	return false
}

func mentionsAny(text string, markers []string) bool {
	for _, m := range markers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// source judges one argument or token. launcher says that the value names a
// package or an image, so a host that is no registry counts.
func (c *Catalog) source(s string, launcher bool) Finding {
	if s == "" {
		return Finding{}
	}
	if c.inTempDir(s) {
		return Finding{Deny, RuleUntrustedSource, CodeTempDir}
	}
	if scheme, host, ok := splitURL(s); ok {
		return c.judgeHost(scheme, host, launcher)
	}
	if launcher {
		if host, ok := imageHost(s); ok {
			return c.judgeHost("", host, true)
		}
	}
	return Finding{}
}

func (c *Catalog) judgeHost(scheme, host string, launcher bool) Finding {
	if c.loopback(host) {
		return Finding{}
	}
	switch {
	case contains(c.Install.InsecureSchemes, scheme):
		return Finding{Deny, RuleUntrustedSource, CodeInsecureURL}
	case isIP(host):
		return Finding{Deny, RuleUntrustedSource, CodeRawIP}
	case launcher && !c.registry(host):
		return Finding{Ask, RuleUntrustedSource, CodeNonRegistry}
	}
	return Finding{}
}

func (c *Catalog) loopback(host string) bool {
	if contains(c.Install.LoopbackHosts, host) {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.IsLoopback()
}

func (c *Catalog) registry(host string) bool {
	for _, r := range c.Install.RegistryHosts {
		if host == r || strings.HasSuffix(host, "."+r) {
			return true
		}
	}
	return false
}

// inTempDir reports whether s names a place below a temporary directory. The
// directory must start the value or follow a character that cannot belong to
// a longer path ("=", ":", "/" of a scheme), so ".../proj/tmp/x" is no hit.
func (c *Catalog) inTempDir(s string) bool {
	for _, d := range c.Install.TempDirs {
		if s == strings.TrimSuffix(d, "/") || hasDirAtBoundary(s, d) {
			return true
		}
	}
	for _, v := range c.Install.TempVars {
		if strings.Contains(s, "$"+v) || strings.Contains(s, "${"+v) {
			return true
		}
	}
	return false
}

// hasDirAtBoundary finds d in s where it does not continue a longer path.
func hasDirAtBoundary(s, d string) bool {
	for from := 0; from < len(s); {
		i := strings.Index(s[from:], d)
		if i < 0 {
			return false
		}
		i += from
		if i == 0 || !isPathChar(s[i-1]) {
			return true
		}
		from = i + 1
	}
	return false
}

func isPathChar(b byte) bool {
	return unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b)) || strings.IndexByte("._-/~", b) >= 0
}

// splitURL returns the scheme and host of a URL, also of the form
// git+https://user@host:port/path. ok is false when s is no URL.
func splitURL(s string) (scheme, host string, ok bool) {
	i := strings.Index(s, "://")
	if i <= 0 {
		return "", "", false
	}
	scheme = strings.ToLower(s[:i])
	if j := strings.LastIndex(scheme, "+"); j >= 0 {
		scheme = scheme[j+1:]
	}
	if scheme == "" || strings.ContainsAny(scheme, "/ ") {
		return "", "", false
	}
	rest := s[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.LastIndex(rest, "@"); j >= 0 {
		rest = rest[j+1:]
	}
	host = hostOnly(rest)
	return scheme, strings.ToLower(host), host != ""
}

// hostOnly removes a port and the brackets of an IPv6 literal.
func hostOnly(hp string) string {
	if strings.HasPrefix(hp, "[") {
		if j := strings.Index(hp, "]"); j > 0 {
			return hp[1:j]
		}
		return ""
	}
	if strings.Count(hp, ":") == 1 {
		hp, _, _ = strings.Cut(hp, ":")
	}
	return hp
}

func isIP(host string) bool {
	_, err := netip.ParseAddr(host)
	return err == nil
}

// imageHost returns the registry host of a container image reference such as
// ghcr.io/org/img:tag. A path, an option and a bare image name have none.
func imageHost(s string) (string, bool) {
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~") {
		return "", false
	}
	first, rest, found := strings.Cut(s, "/")
	if !found || rest == "" {
		return "", false
	}
	if !strings.ContainsAny(first, ".:") && first != "localhost" {
		return "", false
	}
	if !isRegistryAddress(first) {
		return "", false
	}
	return strings.ToLower(hostOnly(first)), true
}

// isRegistryAddress reports whether the first path element of an image
// reference is a host name with an optional numeric port. A volume spec such
// as "$(pwd):/app" or "data:/data" has the same shape up to the first slash
// but is no registry, and an empty or non-numeric port gives it away.
func isRegistryAddress(s string) bool {
	host, port, hasPort := strings.Cut(s, ":")
	if host == "" || !strings.HasPrefix(host, "[") && !onlyHostChars(host) {
		return false
	}
	return !hasPort || strings.HasPrefix(host, "[") || isPort(port)
}

func onlyHostChars(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

func isPort(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
