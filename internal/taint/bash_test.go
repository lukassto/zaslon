package taint

import (
	"strings"
	"testing"
)

func inv(name string, args ...string) Invocation { return Invocation{Name: name, Args: args} }

func TestClassifyBash(t *testing.T) {
	tests := []struct {
		name string
		cmds []Invocation
		ok   bool
		ref  string
		tier Tier
	}{
		{"curl url", []Invocation{inv("curl", "-s", "https://Example.com:8443/a?q=1")}, true, "example.com", TierUntrusted},
		{"curl credentials in url", []Invocation{inv("curl", "https://user:pw@evil.example/x")}, true, "evil.example", TierUntrusted},
		{"curl without url", []Invocation{inv("curl", "example.com")}, true, "curl", TierUntrusted},
		{"curl option value url", []Invocation{inv("curl", "--url=https://a.example/x")}, true, "a.example", TierUntrusted},
		{"curl header is not a url", []Invocation{inv("curl", "-H", "Referer: http://r.example", "https://a.example")}, true, "a.example", TierUntrusted},
		{"curl localhost is semi", []Invocation{inv("curl", "http://localhost:8080/health")}, true, "localhost", TierSemi},
		{"curl loopback v6", []Invocation{inv("curl", "http://[::1]:80/")}, true, "::1", TierSemi},
		{"curl local and remote", []Invocation{inv("curl", "http://127.0.0.1/", "https://r.example")}, true, "127.0.0.1", TierUntrusted},
		{"upper case name", []Invocation{inv("CURL", "https://a.example")}, true, "a.example", TierUntrusted},
		{"wget", []Invocation{inv("wget", "-qO-", "https://a.example")}, true, "a.example", TierUntrusted},
		{"gh api", []Invocation{inv("gh", "api", "repos/x/y/issues")}, true, "gh", TierUntrusted},
		{"gh pr list", []Invocation{inv("gh", "pr", "list")}, false, "", 0},
		{"npm view", []Invocation{inv("npm", "view", "left-pad")}, true, "npm", TierUntrusted},
		{"npm install", []Invocation{inv("npm", "install")}, false, "", 0},
		{"pip download", []Invocation{inv("pip", "download", "x")}, true, "pip", TierUntrusted},
		{"kubectl logs after namespace flag", []Invocation{inv("kubectl", "-n", "prod", "logs", "web")}, true, "kubectl", TierUntrusted},
		{"kubectl get", []Invocation{inv("kubectl", "get", "pods")}, false, "", 0},
		{"docker pull is semi", []Invocation{inv("docker", "pull", "alpine")}, true, "docker", TierSemi},
		{"docker ps", []Invocation{inv("docker", "ps")}, false, "", 0},
		{"git clone https", []Invocation{inv("git", "clone", "https://github.com/a/b.git")}, true, "github.com", TierSemi},
		{"git clone scp", []Invocation{inv("git", "clone", "git@github.com:a/b.git")}, true, "github.com", TierSemi},
		{"git clone local path", []Invocation{inv("git", "clone", "../repo")}, false, "", 0},
		{"git clone file url", []Invocation{inv("git", "clone", "file:///srv/repo")}, false, "", 0},
		{"git clone localhost", []Invocation{inv("git", "clone", "http://localhost/r.git")}, false, "", 0},
		{"git fetch", []Invocation{inv("git", "fetch", "origin")}, true, "git", TierSemi},
		{"git status", []Invocation{inv("git", "status")}, false, "", 0},
		{"flag values count as words, which errs toward taint", []Invocation{inv("git", "commit", "-m", "fetch")}, true, "git", TierSemi},
		{"flag does not count as word", []Invocation{inv("git", "--fetch")}, false, "", 0},
		{"worst tier wins", []Invocation{inv("git", "fetch"), inv("curl", "https://a.example")}, true, "a.example", TierUntrusted},
		{"first of equal tiers", []Invocation{inv("wget", "https://a.example"), inv("curl", "https://b.example")}, true, "a.example", TierUntrusted},
		{"ls", []Invocation{inv("ls", "-la")}, false, "", 0},
		{"unresolved name", []Invocation{inv("", "x")}, false, "", 0},
		{"nothing", nil, false, "", 0},
		{"bracket without end", []Invocation{inv("curl", "http://[::1")}, true, "curl", TierUntrusted},
		{"empty host", []Invocation{inv("curl", "http:///x")}, true, "curl", TierUntrusted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, ok := ClassifyBash(tt.cmds)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v (%+v)", ok, tt.ok, src)
			}
			if ok && (src.Kind != KindBashNetwork || src.Ref != tt.ref || src.Tier != tt.tier) {
				t.Errorf("src = %+v, want ref %q tier %v", src, tt.ref, tt.tier)
			}
		})
	}
}

func TestBashRuleDataIsDocumentedAndConsistent(t *testing.T) {
	if KindBashNetwork != "bash-network" {
		t.Errorf("kind changed: %q", KindBashNetwork)
	}
	for i, r := range defaults.Classify.Bash.Rules {
		if r.Kind != KindBashNetwork {
			t.Errorf("rule %d kind %q", i+1, r.Kind)
		}
	}
}

func TestInvalidBashConfigIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"local tier", func(c *Config) { c.Classify.Bash.LocalTier = "trusted" }, "classify.bash needs"},
		{"local hosts", func(c *Config) { c.Classify.Bash.LocalHosts = nil }, "classify.bash needs"},
		{"rule tier", func(c *Config) { c.Classify.Bash.Rules[0].Tier = "x" }, "bash rule #1"},
		{"rule ref", func(c *Config) { c.Classify.Bash.Rules[0].Ref = "path" }, "bash rule #1"},
		{"rule commands", func(c *Config) { c.Classify.Bash.Rules[0].Commands = nil }, "bash rule #1"},
		{"rule empty command", func(c *Config) { c.Classify.Bash.Rules[0].Commands = []string{""} }, "bash rule #1"},
		{"rule kind", func(c *Config) { c.Classify.Bash.Rules[0].Kind = "" }, "bash rule #1"},
		{"kind too long", func(c *Config) { c.Classify.Bash.Rules[0].Kind = strings.Repeat("k", 33) }, "longer than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := mustDefaults()
			cfg.Classify.Bash.Rules = append([]BashRule(nil), cfg.Classify.Bash.Rules...)
			tt.mutate(&cfg)
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate = %v, want %q", err, tt.want)
			}
		})
	}
}
