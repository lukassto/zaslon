package settings

import (
	"testing"
	"time"
)

func popupSource(body string) Source {
	return Source{Scope: ScopeUser, Path: "settings.json", Data: []byte(body)}
}

func TestPopupTimeoutIsReadFromThePermissionRequestEntry(t *testing.T) {
	c := MustDefaults()
	got, ok := c.PopupTimeout([]Source{popupSource(`{"hooks":{"PermissionRequest":[{"matcher":"*","hooks":[{"type":"command","command":"/usr/local/bin/zaslon popup hook","timeout":90}]}]}}`)})
	if !ok || got != 90*time.Second {
		t.Errorf("timeout %v %v", got, ok)
	}
}

func TestPopupTimeoutTakesTheShortestAndIgnoresOtherHooks(t *testing.T) {
	c := MustDefaults()
	user := popupSource(`{"hooks":{"PermissionRequest":[{"hooks":[{"type":"command","command":"zaslon popup hook","timeout":330}]}],"PreToolUse":[{"hooks":[{"type":"command","command":"zaslon popup hook","timeout":5}]}]}}`)
	project := popupSource(`{"hooks":{"PermissionRequest":[{"hooks":[{"type":"command","command":"zaslon","args":["popup","hook"],"timeout":60},{"type":"command","command":"other popup hook","timeout":1}]}]}}`)
	got, ok := c.PopupTimeout([]Source{user, project, {Scope: ScopeLocal}})
	if !ok || got != 60*time.Second {
		t.Errorf("timeout %v %v", got, ok)
	}
}

func TestPopupTimeoutIsUnknownWithoutAnEntryOrATimeout(t *testing.T) {
	c := MustDefaults()
	for name, body := range map[string]string{
		"none":       `{}`,
		"no timeout": `{"hooks":{"PermissionRequest":[{"hooks":[{"type":"command","command":"zaslon popup hook"}]}]}}`,
		"broken":     `{"hooks":`,
	} {
		if got, ok := c.PopupTimeout([]Source{popupSource(body)}); ok {
			t.Errorf("%s: %v", name, got)
		}
	}
}
