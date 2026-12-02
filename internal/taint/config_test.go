package taint

import (
	"io/fs"
	"runtime"
	"strings"
	"testing"
)

func TestInvalidConfigIsRejected(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"max sources", func(c *Config) { c.Limits.MaxSources = 0 }, "limits.max_sources"},
		{"max kind", func(c *Config) { c.Limits.MaxKind = -1 }, "limits.max_kind"},
		{"max ref", func(c *Config) { c.Limits.MaxRef = 0 }, "limits.max_ref"},
		{"max file", func(c *Config) { c.Limits.MaxFileSize = 0 }, "limits.max_file_bytes"},
		{"max sidecar", func(c *Config) { c.Limits.MaxSidecar = 0 }, "limits.max_sidecar_bytes"},
		{"sidecar equals session suffix", func(c *Config) { c.Files.SidecarSuffixes = []string{c.Files.SessionSuffix} }, "files.sidecar_suffixes"},
		{"sidecar with separator", func(c *Config) { c.Files.SidecarSuffixes = []string{"/x"} }, "files.sidecar_suffixes"},
		{"lock name", func(c *Config) { c.Files.LockName = "" }, "files.lock_name"},
		{"tmp prefix with separator", func(c *Config) { c.Files.TmpPrefix = "a/b" }, "files.tmp_prefix"},
		{"suffix", func(c *Config) { c.Files.SessionSuffix = "" }, "files.session_suffix"},
		{"dir mode", func(c *Config) { c.Files.DirMode = 0 }, "files.dir_mode"},
		{"lock mode type bits", func(c *Config) { c.Files.LockMode = fs.ModeDir | 0o600 }, "files.lock_mode"},
		{"lock wait", func(c *Config) { c.Locks.Wait = 0 }, "locks.wait"},
		{"lock poll", func(c *Config) { c.Locks.Poll = 0 }, "locks.poll"},
		{"override env", func(c *Config) { c.Paths.OverrideEnv = "" }, "paths.override_env"},
		{"default dir", func(c *Config) { c.Paths.DefaultDir = nil }, "paths.default_dir"},
		{"rule without kind", func(c *Config) { c.Classify.Tools[0].Kind = "" }, "classify rule #1"},
		{"rule bad tier", func(c *Config) { c.Classify.Tools[0].Tier = "bad" }, "classify rule #1"},
		{"rule trusted tier", func(c *Config) { c.Classify.Tools[1].Tier = "trusted" }, "classify rule #2"},
		{"rule matches nothing", func(c *Config) { c.Classify.Tools[1].Prefix = "" }, "classify rule #2"},
		{"rule kind too long", func(c *Config) { c.Classify.Tools[0].Kind = strings.Repeat("k", 33) }, "longer than limits.max_kind"},
		{"read tier", func(c *Config) { c.Classify.Read.Tier = "trusted" }, "classify.read"},
		{"read ref", func(c *Config) { c.Classify.Read.Ref = "" }, "classify.read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := DefaultConfig()
			if err != nil {
				t.Fatal(err)
			}
			tt.mutate(&cfg)
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Validate = %v, want it to mention %q", err, tt.want)
			}
			if _, err := New(t.TempDir(), cfg, SystemDeps(cfg)); err == nil {
				t.Error("New must refuse an invalid configuration")
			}
			if _, err := NewClassifier(cfg); err == nil && strings.Contains(tt.name, "rule") {
				t.Error("NewClassifier must refuse an invalid configuration")
			}
		})
	}
}

func TestParseConfigRejectsUnknownFieldsAndSyntax(t *testing.T) {
	if _, err := ParseConfig([]byte("limits:\n  bogus: 1\n")); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("an unknown field must be an error, got %v", err)
	}
	if _, err := ParseConfig([]byte("limits: [")); err == nil {
		t.Error("broken YAML must be an error")
	}
	if _, err := ParseConfig(nil); err == nil {
		t.Error("an empty document must fail validation")
	}
}

func TestStateDirPerPlatform(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	env := map[string]string{"HOME": "/h", "USERPROFILE": `C:\u`, "LOCALAPPDATA": "/local"}
	tests := []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"linux", env, "/h/.local/state/zaslon"},
		{"darwin", env, "/h/Library/Application Support/zaslon/state"},
		{"windows", env, "/local/zaslon/state"},
		{"windows", map[string]string{"USERPROFILE": "/u"}, "/u/.local/state/zaslon"},
		{"linux", map[string]string{"HOME": "/h", "ZASLON_STATE_DIR": "/o", "XDG_STATE_HOME": "/x"}, "/o"},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			got, err := defaults.StateDir(lookup(tt.env), tt.goos)
			if err != nil || got != tt.want {
				t.Errorf("StateDir = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
	if _, err := defaults.StateDir(lookup(nil), "linux"); err == nil || !strings.Contains(err.Error(), "no home directory") {
		t.Errorf("without a home directory, err = %v", err)
	}
	if _, err := DefaultDir(lookup(nil)); err == nil {
		t.Error("DefaultDir without any variable must fail")
	}
}

func TestCustomClassifierRules(t *testing.T) {
	cfg := defaults
	cfg.Classify.Tools = []ToolRule{{Kind: "issue", Tier: "semi", Names: []string{"Gh"}, Prefix: "gh_"}}
	cfg.Classify.Read.Ref = "elsewhere"
	c, err := NewClassifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Gh", "gh_view"} {
		if src, ok := c.ClassifyTool(name); !ok || src.Kind != "issue" || src.Tier != TierSemi || src.Ref != name {
			t.Errorf("ClassifyTool(%q) = %+v, %v", name, src, ok)
		}
	}
	if _, ok := c.ClassifyTool("WebFetch"); ok {
		t.Error("the default rule must be gone")
	}
	if src, ok := c.ClassifyRead("/a", ""); !ok || src.Ref != "elsewhere" {
		t.Errorf("ClassifyRead = %+v, %v", src, ok)
	}
}

func TestParseTier(t *testing.T) {
	for _, tier := range []Tier{TierTrusted, TierSemi, TierUntrusted} {
		if got, ok := ParseTier(tier.String()); !ok || got != tier {
			t.Errorf("ParseTier(%q) = %v, %v", tier, got, ok)
		}
	}
	if _, ok := ParseTier("tier(9)"); ok {
		t.Error("an invalid name must not parse")
	}
}

func BenchmarkColdLoadConfig(b *testing.B) {
	for range b.N {
		if _, err := DefaultConfig(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkColdClassifyTool(b *testing.B) {
	for range b.N {
		if _, ok := ClassifyTool("WebFetch"); !ok {
			b.Fatal("not classified")
		}
	}
}

func BenchmarkWarmClassifyTool(b *testing.B) {
	c, err := NewClassifier(defaults)
	if err != nil {
		b.Fatal(err)
	}
	for range b.N {
		_, _ = c.ClassifyTool("mcp__x__y")
	}
}
