package approval

import (
	"bufio"
	"path/filepath"
	"strings"
)

// RemoteOf returns the normalised URL of the "origin" remote of the git
// repository at dir, or "" when there is none. It reads .git/config only.
func RemoteOf(fsys interface{ ReadFile(string) ([]byte, error) }, dir string) string {
	data, err := fsys.ReadFile(filepath.Join(dir, ".git", "config"))
	if err != nil {
		return ""
	}
	inOrigin := false
	sc := bufio.NewScanner(strings.NewReader(string(data)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(line, "["):
			inOrigin = line == `[remote "origin"]`
		case inOrigin && strings.HasPrefix(line, "url"):
			_, v, ok := strings.Cut(line, "=")
			if ok {
				return NormaliseRemote(strings.TrimSpace(v))
			}
		}
	}
	return ""
}

// NormaliseRemote makes the spellings of one remote equal: no scheme, no user
// information (a token in a URL must never reach a file), no ".git" suffix and
// "host/path" for the scp form.
func NormaliseRemote(raw string) string {
	s := strings.TrimSpace(raw)
	if _, rest, ok := strings.Cut(s, "://"); ok {
		s = rest
	}
	if at := strings.LastIndex(s, "@"); at >= 0 && at < strings.IndexAny(s+"/", "/") {
		s = s[at+1:]
	}
	if host, path, ok := strings.Cut(s, ":"); ok && !strings.Contains(host, "/") && !startsWithDigit(path) {
		s = host + "/" + path
	}
	return strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git"))
}

func startsWithDigit(s string) bool { return s != "" && s[0] >= '0' && s[0] <= '9' }
