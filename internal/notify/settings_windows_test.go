//go:build windows

package notify

import "testing"

// TestSettingsTakeWindowsPaths checks the credential file paths on the host
// that runs the guard: a drive path and the home shorthand are accepted, a
// path without a drive is not absolute on Windows and is refused.
func TestSettingsTakeWindowsPaths(t *testing.T) {
	cfg := mustConfig(t)
	doc := func(file string) []byte {
		return []byte("version: 1\nchannels:\n  phone:\n    type: ntfy\n    enabled: true\n    server: https://ntfy.example.org\n    topic: zaslon-test\n    token: {file: '" + file + "'}\nroutes:\n  ask_waiting: {to: [phone]}\n")
	}
	for _, ok := range []string{`C:\Users\p\ntfy.token`, "~/ntfy.token"} {
		if _, err := ParseSettings(cfg, doc(ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if _, err := ParseSettings(cfg, doc("/home/p/ntfy.token")); err == nil {
		t.Error("a path without a drive was accepted")
	}
}
