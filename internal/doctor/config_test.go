package doctor

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/settings"
)

func TestDefaultsValid(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Host.RequiredTools; len(got) == 0 || got[len(got)-1] != "mcp__server__tool" {
		t.Errorf("required tools %v", got)
	}
	// The matcher the installer writes must satisfy the checks of the doctor.
	st := settings.MustDefaults()
	h := &hostChecks{cfg: c, st: st}
	for _, tool := range c.Host.RequiredTools {
		if ok, err := h.matcherCovers(st.Matcher(), tool); err != nil || !ok {
			t.Errorf("the installer's matcher misses %s (%v)", tool, err)
		}
	}
}

// TestTextIDs checks that every id the code uses exists and none is unused.
func TestTextIDs(t *testing.T) {
	c := MustDefaults()
	files, _ := filepath.Glob("*.go")
	used := map[string]bool{}
	direct := regexp.MustCompile(`(?:text|Text|bug|unknown|plural)\(\s*(?:&c, \w+, )?"([a-z_.-]+)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range direct.FindAllStringSubmatch(string(src), -1) {
			used[m[1]] = true
		}
		// Ids passed as plain strings: any literal that names a catalogue id.
		for _, m := range regexp.MustCompile(`"([a-z_]+(?:\.[a-z_-]+)+)"`).FindAllStringSubmatch(string(src), -1) {
			if c.texts.Has(m[1]) {
				used[m[1]] = true
			}
		}
	}
	for _, k := range c.texts.Keys() {
		// Ids built from a prefix: titles by check id, badges by status,
		// names of opaque sources.
		prefixed := strings.HasPrefix(k, "title.") || strings.HasPrefix(k, "badge.") || strings.HasPrefix(k, "sources.name.")
		if !used[k] && !prefixed {
			t.Errorf("text id %s is not used", k)
		}
	}
	for _, id := range []string{IDHookPre, IDHookPost, IDHookPrompt, IDOnFailure, IDMatcher, IDBinary, IDVersion, IDSwitches, IDSources, IDWritable, IDSandbox, IDSelftest} {
		if !c.texts.Has("title." + id) {
			t.Errorf("check %s has no title", id)
		}
	}
	for _, o := range c.OpaqueSources {
		for _, src := range o {
			if !c.texts.Has("sources.name." + src.ID) {
				t.Errorf("opaque source %s has no name", src.ID)
			}
		}
	}
}

func TestParseConfigErrors(t *testing.T) {
	good := string(configYAML)
	tests := []struct{ name, from, to, want string }{
		{"unknown key", "host:", "bogus: 1\nhost:", "bogus"},
		{"bad pattern", `version_pattern: '(\d+)\.(\d+)\.(\d+)'`, `version_pattern: '('`, "version_pattern"},
		{"wrong groups", `version_pattern: '(\d+)\.(\d+)\.(\d+)'`, `version_pattern: '(\d+)'`, "three groups"},
		{"bad exact pattern", `exact_matcher_pattern: '^[A-Za-z0-9_ ,|-]*$'`, `exact_matcher_pattern: '['`, "exact_matcher_pattern"},
		{"bad mask", `mode_exec: "0111"`, `mode_exec: "rwx"`, "octal"},
		{"zero mask", `mode_exec: "0111"`, `mode_exec: "0"`, "must not be zero"},
		{"zero timeout", "version_timeout: 2s", "version_timeout: 0s", "must be positive"},
		{"no command", "claude_command: claude", `claude_command: ""`, "must be set"},
		{"no probe tool", "    tool: Bash\n    command_parts: [\"echo ok\"]", "    tool: \"\"\n    command_parts: [\"echo ok\"]", "needs a tool"},
		{"no decisions", "guarded_decisions: [ask, deny]", "guarded_decisions: []", "must not be empty"},
		{"bad source kind", "kind: registry", "kind: sometimes", "kind file or registry"},
		{"no state env", "state_env: ZASLON_STATE_DIR", `state_env: ""`, "must be set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := strings.Replace(good, tt.from, tt.to, 1)
			if doc == good {
				t.Fatalf("the replacement %q did not apply", tt.from)
			}
			if _, err := parseConfig([]byte(doc), textsYAML); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	if _, err := parseConfig([]byte(good), []byte("- x")); err == nil {
		t.Error("broken texts must fail")
	}
}
