package taint

import "testing"

func TestNewHostSetRejectsWideOrBrokenPatterns(t *testing.T) {
	for _, p := range []string{
		"*", "*.", "*.dev", "*.com", "0.0.0.0/0", "::/0", "10.0.0.0/7", "2001:db8::/15",
		"https://git.example.org", "git.example.org/path", "git.example.org:22", "-bad.example.org",
		"bad-.example.org", "exa mple.org", "", "10.66.66.0/33",
	} {
		if _, err := NewHostSet([]string{p}); err == nil {
			t.Errorf("NewHostSet(%q) accepted a pattern it must reject", p)
		}
	}
}

func TestHostSetContains(t *testing.T) {
	s, err := NewHostSet([]string{"10.66.66.0/24", "*.Example.org", "git.other.net", "192.0.2.7", "2001:db8:1::/48"})
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]bool{
		"10.66.66.4":          true,
		"10.66.67.4":          false,
		"secrets.example.org": true,
		"a.b.example.org":     true,
		"example.org":         false, // a wildcard trusts subdomains, not the domain itself
		"evilexample.org":     false,
		"example.org.evil.io": false,
		"git.other.net":       true,
		"sub.git.other.net":   false,
		"192.0.2.7":           true,
		"192.0.2.8":           false,
		"[2001:db8:1::5]":     true,
		"2001:db8:2::5":       false,
		"":                    false,
	} {
		if got := s.Contains(host); got != want {
			t.Errorf("Contains(%q) = %v, want %v", host, got, want)
		}
	}
	if (HostSet{}).Contains("10.66.66.4") {
		t.Error("the zero set must trust nothing")
	}
}

func TestClassifyBashTrusting(t *testing.T) {
	c, err := defaultClassifier()
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := NewHostSet([]string{"10.66.66.0/24", "*.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		cmds  []Invocation
		taint bool
	}{
		{"own server", []Invocation{{Name: "curl", Args: []string{"-s", "http://10.66.66.4:8200/v1/sys/health"}}}, false},
		{"own domain", []Invocation{{Name: "curl", Args: []string{"https://secrets.example.org/v1/x"}}}, false},
		{"own and foreign", []Invocation{{Name: "curl", Args: []string{"https://secrets.example.org/a", "https://evil.test/b"}}}, true},
		{"foreign", []Invocation{{Name: "curl", Args: []string{"https://evil.test/b"}}}, true},
		{"own then foreign command", []Invocation{
			{Name: "curl", Args: []string{"https://secrets.example.org/a"}},
			{Name: "wget", Args: []string{"https://evil.test/b"}},
		}, true},
		{"no host named", []Invocation{{Name: "gh", Args: []string{"api", "repos/x/y"}}}, true},
		{"clone of own server", []Invocation{{Name: "git", Args: []string{"clone", "git@git.example.org:team/repo.git"}}}, false},
	}
	for _, tc := range cases {
		if _, got := c.ClassifyBashTrusting(tc.cmds, trusted); got != tc.taint {
			t.Errorf("%s: tainted = %v, want %v", tc.name, got, tc.taint)
		}
		if _, got := c.ClassifyBash(tc.cmds); tc.name == "own server" && !got {
			t.Errorf("%s: without trusted hosts the fetch must still taint", tc.name)
		}
	}
}

func TestContainsURL(t *testing.T) {
	s, err := NewHostSet([]string{"*.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	for raw, want := range map[string]bool{
		"https://docs.example.org/page": true,
		"https://example.org.evil.test": false,
		"/etc/hosts":                    false,
		"file:///docs.example.org":      false,
	} {
		if got := s.ContainsURL(raw); got != want {
			t.Errorf("ContainsURL(%q) = %v, want %v", raw, got, want)
		}
	}
}

func FuzzHostSetContains(f *testing.F) {
	for _, seed := range []string{"10.66.66.4", "secrets.example.org", "[::1]", "", "a..b", "example.org."} {
		f.Add(seed)
	}
	s, err := NewHostSet([]string{"10.66.66.0/24", "*.example.org", "git.other.net"})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, host string) {
		_ = s.Contains(host)
		_ = s.ContainsURL(host)
		if _, err := NewHostSet([]string{host}); err == nil && host == "*" {
			t.Fatal("a bare star must never parse")
		}
	})
}
