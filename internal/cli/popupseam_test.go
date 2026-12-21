//go:build !zaslon_e2e

package cli

import "testing"

// A normal build must not let the environment replace the window program, the
// sound player or the state directory.
func TestPopupOverridesAreIgnoredInANormalBuild(t *testing.T) {
	t.Parallel()
	env := map[string]string{
		"ZASLON_POPUP_HOME": "/tmp/elsewhere", "ZASLON_POPUP_OSASCRIPT": "/tmp/fake-osascript", "ZASLON_POPUP_AFPLAY": "/tmp/fake-afplay",
	}
	state, osascript, afplay := popupOverrides(func(k string) string { return env[k] })
	if state != "" || osascript != "" || afplay != "" {
		t.Errorf("overrides took effect: %q %q %q", state, osascript, afplay)
	}
}
