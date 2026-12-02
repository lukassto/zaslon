package config

import "testing"

func TestAuthRequiredIsManagedOnly(t *testing.T) {
	const user, managed = "/u/config.yml", "/m/zaslon-managed.yml"
	tests := []struct {
		name    string
		files   map[string]string
		want    bool
		wantErr bool
	}{
		{"managed requires", map[string]string{managed: "auth:\n  required: true\n"}, true, false},
		{"managed without it", map[string]string{managed: "mode: enforce\n"}, false, false},
		{"user file cannot set it", map[string]string{user: "auth:\n  required: true\n"}, false, true},
		{"must be a bool", map[string]string{managed: "auth:\n  required: maybe\n"}, false, true},
		{"unknown field", map[string]string{managed: "auth:\n  other: true\n"}, false, true},
		{"section expected", map[string]string{managed: "auth: true\n"}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Resolve(Sources{FS: newMem(tt.files), Path: user, ManagedPath: managed, Getenv: func(string) string { return "" }})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if err == nil && res.Config.Auth.Required != tt.want {
				t.Errorf("required = %v, want %v", res.Config.Auth.Required, tt.want)
			}
		})
	}
}
