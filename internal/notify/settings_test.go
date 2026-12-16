package notify

import (
	"strings"
	"testing"
)

func TestParseSettingsAcceptsTheFixtures(t *testing.T) {
	posixFixtures(t)
	cfg := mustConfig(t)
	for name, doc := range map[string]string{"two": twoChannels, "one": oneChannel} {
		s, err := ParseSettings(cfg, []byte(doc))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s.Timeout != cfg.Defaults.Timeout || s.Rate.Max != cfg.Defaults.RateMax || s.Dedupe.Window != cfg.Defaults.DedupeWindow {
			t.Errorf("%s: defaults not filled: %+v", name, s)
		}
	}
}

func TestParseSettingsRejects(t *testing.T) {
	cfg := mustConfig(t)
	const canary = "SECRET-CANARY-VALUE"
	base := func(channel string) string {
		return "version: 1\nchannels:\n  c:\n" + channel + "\nroutes:\n  ask_waiting: {to: [c]}\n"
	}
	tests := []struct {
		name, doc, want string
	}{
		{"inline url", base("    type: slack\n    enabled: true\n    url: https://hooks.example/" + canary), "channels.c.url: holds a secret inline"},
		{"inline token", base("    type: ntfy\n    enabled: true\n    server: https://n.example\n    topic: t\n    token: " + canary), "channels.c.token: holds a secret inline"},
		{"inline telegram token", base("    type: telegram\n    enabled: true\n    chat_id: 5\n    token: " + canary), "channels.c.token: holds a secret inline"},
		{"both references", base("    type: slack\n    enabled: true\n    url: {keychain: a, file: /x}"), "must be {keychain: NAME} or {file: PATH}"},
		{"relative file", base("    type: slack\n    enabled: true\n    url: {file: rel/path}"), "absolute path"},
		{"bad keychain name", base("    type: slack\n    enabled: true\n    url: {keychain: 'a b'}"), "keychain name"},
		{"unknown type", base("    type: pager\n    enabled: true"), "channels.c.type"},
		{"missing field", base("    type: ntfy\n    enabled: true\n    server: https://n.example"), "channels.c.topic: is required"},
		{"field of another type", base("    type: slack\n    enabled: true\n    url: {keychain: a}\n    topic: t"), "channels.c.topic: is not a setting"},
		{"plain http server", base("    type: ntfy\n    enabled: true\n    server: http://n.example\n    topic: t"), "must use https"},
		{"server with user", base("    type: ntfy\n    enabled: true\n    server: https://u:p@n.example\n    topic: t"), "plain address"},
		{"relative command", base("    type: command\n    enabled: true\n    command: notify-me"), "absolute path"},
		{"unknown key", base("    type: slack\n    enabled: true\n    url: {keychain: a}\n    colour: red"), "unknown"},
		{"unknown route kind", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  deny: {to: [c]}\n", "unknown event kind"},
		{"route to nothing", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  ask_waiting: {to: [d]}\n", "not defined"},
		{"empty route", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  ask_waiting: {to: []}\n", "names no channel"},
		{"lead on ask", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  ask_waiting: {to: [c], lead: 5m}\n", "only release_expiring"},
		{"min wait on redaction", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  secret_redacted: {to: [c], min_wait: 1m}\n", "only ask_waiting"},
		{"min wait too long", "version: 1\nchannels:\n  c: {type: command, enabled: true, command: /bin/x}\nroutes:\n  ask_waiting: {to: [c], min_wait: 3h}\n", "allowed range"},
		{"bad version", "version: 2\n", "version"},
		{"bad quiet", "version: 1\nquiet_hours: {from: '25:00', to: '07:00'}\n", "HH:MM"},
		{"wrong type", "version: 1\ntimeout: [1]\n", "wrong type"},
		{"too many sends", "version: 1\nrate_limit: {max: 100000, per: 1h}\n", "rate_limit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseSettings(cfg, []byte(tc.doc))
			if err == nil {
				t.Fatal("want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
			if strings.Contains(err.Error(), canary) {
				t.Errorf("the error quotes the secret: %q", err)
			}
		})
	}
}

func TestParseSettingsAllowsLoopbackHTTP(t *testing.T) {
	doc := "version: 1\nchannels:\n  c: {type: ntfy, enabled: true, server: 'http://localhost:8080', topic: t}\n"
	if _, err := ParseSettings(mustConfig(t), []byte(doc)); err != nil {
		t.Error(err)
	}
	doc = "version: 1\nchannels:\n  c: {type: ntfy, enabled: true, server: 'http://ntfy.lan', topic: t, allow_http: true}\n"
	if _, err := ParseSettings(mustConfig(t), []byte(doc)); err != nil {
		t.Error(err)
	}
}

func TestParseSettingsEmptyFileIsInvalid(t *testing.T) {
	if _, err := ParseSettings(mustConfig(t), nil); err == nil {
		t.Error("an empty file has no version")
	}
}

func TestParseSettingsTooLarge(t *testing.T) {
	cfg := mustConfig(t)
	if _, err := ParseSettings(cfg, []byte(strings.Repeat("#", int(cfg.Limits.SettingsSize)+1))); err == nil {
		t.Error("want an error")
	}
}

func FuzzParseSettings(f *testing.F) {
	cfg, err := DefaultConfig()
	if err != nil {
		f.Fatal(err)
	}
	f.Add([]byte(twoChannels))
	f.Add([]byte(oneChannel))
	f.Add([]byte("version: 1\nchannels: {a: {type: slack, url: plain}}"))
	f.Add([]byte("{{{{"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := ParseSettings(cfg, data)
		if err != nil {
			return
		}
		// What loads must also validate again, and hold no inline secret.
		if err := s.Validate(cfg); err != nil {
			t.Errorf("a loaded document does not validate: %v", err)
		}
		for name, c := range s.Channels {
			if c.URL.Inline || c.Token.Inline {
				t.Errorf("channel %s kept an inline secret", name)
			}
		}
	})
}
