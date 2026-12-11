package notify

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDefaultsAreValid(t *testing.T) {
	cfg := mustConfig(t)
	texts := mustTexts(t)
	for _, k := range Kinds() {
		if texts.Title[string(k)] == "" {
			t.Errorf("kind %s has no title", k)
		}
	}
	for _, typ := range ChannelTypes() {
		if _, ok := cfg.Types[typ]; !ok {
			t.Errorf("type %s has no field set", typ)
		}
	}
	if !cfg.Bounds.Timeout.Contains(cfg.Defaults.Timeout) {
		t.Error("the default timeout is outside its bound")
	}
}

func TestParseConfigRejects(t *testing.T) {
	good := string(configYAML)
	tests := []struct {
		name, from, to string
	}{
		{"unknown key", "version: 1", "version: 1\nsurprise: true"},
		{"empty service", "keychain_service: zaslon-notify", `keychain_service: ""`},
		{"public mode", "file_mode: 0o600", "file_mode: 0o644"},
		{"default outside bound", "timeout: 5s", "timeout: 10m"},
		{"zero outbox", "outbox_files: 200", "outbox_files: 0"},
		{"type without required", "webhook:  {required: [url], optional: [token, allow_http]}", "webhook:  {required: [], optional: []}"},
		{"unknown field in type", "slack:    {required: [url], optional: []}", "slack:    {required: [url], optional: [secret]}"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(good, tc.from) {
				t.Fatalf("fixture text %q not found", tc.from)
			}
			if _, err := ParseConfig([]byte(strings.Replace(good, tc.from, tc.to, 1))); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestEveryTypeFieldIsKnown(t *testing.T) {
	cfg := mustConfig(t)
	for typ, fields := range cfg.Types {
		for _, f := range slices.Concat(fields.Required, fields.Optional) {
			if !slices.Contains(allFields(), f) {
				t.Errorf("%s: unknown field %s", typ, f)
			}
		}
	}
}

func TestRangeContains(t *testing.T) {
	r := Range[time.Duration]{Min: time.Second, Max: time.Minute}
	for d, want := range map[time.Duration]bool{0: false, time.Second: true, time.Minute: true, time.Hour: false} {
		if got := r.Contains(d); got != want {
			t.Errorf("Contains(%v) = %v", d, got)
		}
	}
}
