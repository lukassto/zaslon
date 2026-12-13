package config

import "testing"

func TestPresenceIsManagedOnly(t *testing.T) {
	const user, managed = "/u/config.yml", "/m/zaslon-managed.yml"
	f, tr := false, true
	tests := []struct {
		name     string
		files    map[string]string
		wantReq  *bool
		wantTerm string
		wantErr  bool
	}{
		{"managed turns it off", map[string]string{managed: "presence:\n  required: false\n"}, &f, "", false},
		{"managed keeps it on", map[string]string{managed: "presence:\n  required: true\n  terminal_strength: strong\n"}, &tr, "strong", false},
		{"grace window", map[string]string{managed: "presence:\n  grace: 2m\n"}, nil, "", false},
		{"grace off", map[string]string{managed: "presence:\n  grace: 0s\n"}, nil, "", false},
		{"grace must be a duration", map[string]string{managed: "presence:\n  grace: soon\n"}, nil, "", true},
		{"grace must not be negative", map[string]string{managed: "presence:\n  grace: -1m\n"}, nil, "", true},
		{"auto for a terminal", map[string]string{managed: "presence:\n  terminal_strength: auto\n"}, nil, "auto", false},
		{"auto is not for a client", map[string]string{managed: "presence:\n  ui_strength: auto\n"}, nil, "", true},
		{"nothing set", map[string]string{managed: "mode: enforce\n"}, nil, "", false},
		{"a user file cannot touch it", map[string]string{user: "presence:\n  required: false\n"}, nil, "", true},
		{"required must be a bool", map[string]string{managed: "presence:\n  required: maybe\n"}, nil, "", true},
		{"strength must be a known word", map[string]string{managed: "presence:\n  ui_strength: weakest\n"}, nil, "", true},
		{"unknown field", map[string]string{managed: "presence:\n  other: true\n"}, nil, "", true},
		{"section expected", map[string]string{managed: "presence: true\n"}, nil, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Resolve(Sources{FS: newMem(tt.files), Path: user, ManagedPath: managed, Getenv: func(string) string { return "" }})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			got := res.Config.Presence
			if (got.Required == nil) != (tt.wantReq == nil) || got.Required != nil && *got.Required != *tt.wantReq {
				t.Errorf("required = %v, want %v", got.Required, tt.wantReq)
			}
			if got.TerminalStrength != tt.wantTerm {
				t.Errorf("terminal_strength = %q, want %q", got.TerminalStrength, tt.wantTerm)
			}
		})
	}
}
