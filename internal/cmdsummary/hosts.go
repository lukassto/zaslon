package cmdsummary

import (
	"regexp"
	"slices"
	"strings"
)

var hostCharsRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// hosts finds the hosts that a network program is given, without any user
// name or password of a URL.
func (r *run) hosts(prog string, args []string) []string {
	var out []string
	first := true
	for _, a := range args {
		if isFlag(a) {
			continue
		}
		h := strings.ToLower(r.disp(r.hostOf(prog, a, first)))
		first = false
		if h != "" && hostCharsRe.MatchString(h) && !slices.Contains(out, h) && len(out) < r.d.Limits.HostsListed {
			out = append(out, h)
		}
	}
	return out
}

// hostOf returns the host an argument names, or "".
func (r *run) hostOf(prog, a string, first bool) string {
	remote := slices.Contains(r.d.RemotePrograms, prog)
	switch {
	case strings.Contains(a, "://"):
		return hostOfURL(a)
	case remote && strings.Contains(a, "@"):
		return hostAfterAt(a)
	case remote && prog != "ssh" && hostColon(a):
		host, _, _ := strings.Cut(a, ":")
		return host
	case first && slices.Contains(r.d.HostFirstPrograms, prog):
		return a
	}
	return ""
}

// hostColon says a looks like host:path, not a local path with a colon.
func hostColon(a string) bool {
	i := strings.Index(a, ":")
	return i > 0 && !strings.ContainsAny(a[:i], "/~")
}

func hostAfterAt(a string) string {
	h := a[strings.LastIndex(a, "@")+1:]
	return h[:indexOrLen(h, ":/")]
}

func hostOfURL(u string) string {
	rest := u[strings.Index(u, "://")+3:]
	rest = rest[:indexOrLen(rest, "/?#")]
	rest = rest[strings.LastIndex(rest, "@")+1:]
	if i := strings.LastIndex(rest, ":"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func indexOrLen(s, chars string) int {
	if i := strings.IndexAny(s, chars); i >= 0 {
		return i
	}
	return len(s)
}
