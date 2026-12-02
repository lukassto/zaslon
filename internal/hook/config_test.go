package hook

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDefaultsValid(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	// The exported constants mirror hook.yml for callers that need a constant.
	if c.Timeout.Default != DefaultTimeout || c.Timeout.Env != EnvTimeout {
		t.Errorf("constants drifted from hook.yml: %v %s", c.Timeout.Default, c.Timeout.Env)
	}
	if c.Events["pre"] != EventPreToolUse || c.Events["post"] != EventPostToolUse {
		t.Errorf("events drifted: %v", c.Events)
	}
}

func TestHostEvent(t *testing.T) {
	c := MustDefaults()
	for in, want := range map[string]string{
		"pre": EventPreToolUse, "post": EventPostToolUse, EventPreToolUse: EventPreToolUse, EventPostToolUse: EventPostToolUse,
	} {
		if got, ok := c.HostEvent(in); !ok || got != want {
			t.Errorf("%s: %q %v", in, got, ok)
		}
	}
	if _, ok := c.HostEvent("Stop"); ok {
		t.Error("an unrelated event must not map")
	}
}

// TestTextIDs checks that every id the code uses exists and none is unused.
func TestTextIDs(t *testing.T) {
	c := MustDefaults()
	files, _ := filepath.Glob("*.go")
	used := map[string]bool{}
	re := regexp.MustCompile(`(?:Text|errorf|failf)\("([a-z_]+\.[a-z_]+)"`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(src), -1) {
			used[m[1]] = true
			if !c.texts.Has(m[1]) {
				t.Errorf("%s uses the unknown text id %s", f, m[1])
			}
		}
	}
	for _, k := range c.texts.Keys() {
		if !used[k] {
			t.Errorf("text id %s is not used", k)
		}
	}
}

func TestParseConfigErrors(t *testing.T) {
	good := string(configYAML)
	tests := []struct{ name, from, to, want string }{
		{"unknown key", "timeout:", "bogus: 1\ntimeout:", "bogus"},
		{"zero default", "default: 2s", "default: 0s", "positive"},
		{"max below default", "max: 10m", "max: 1s", "positive"},
		{"no env", "env: ZASLON_HOOK_TIMEOUT", `env: ""`, "timeout.env"},
		{"no post", "  post: PostToolUse", "  other: PostToolUse", "events.post"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := strings.Replace(good, tt.from, tt.to, 1)
			if doc == good {
				t.Fatal("replacement did not apply")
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

func TestMebibytes(t *testing.T) {
	if got := mebibytes(MaxInputBytes); got != "8 MiB" {
		t.Error(got)
	}
}
