package config

import "testing"

func TestModeAndMonitorRulesValidation(t *testing.T) {
	tests := []struct {
		key, value string
		ok         bool
	}{
		{"mode", "enforce", true},
		{"mode", "monitor", true},
		{"mode", "observe", false},
		{"mode", "", false},
		{"monitor_rules", "", true},
		{"monitor_rules", "git.force-push,network.*", true},
		{"monitor_rules", "selfprotect.zaslon-cli", true},
		{"monitor_rules", "git force", false},
		{"monitor_rules", "*", false},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			c, err := Defaults()
			if err != nil {
				t.Fatal(err)
			}
			k, ok := Lookup(tt.key)
			if !ok {
				t.Fatal("unknown key")
			}
			if err := k.Set(&c, tt.value); (err == nil) != tt.ok {
				t.Errorf("Set(%q) error = %v, want ok=%v", tt.value, err, tt.ok)
			}
		})
	}
}

func TestMonitorDefaultsEnforce(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "enforce" || len(c.MonitorRules) != 0 {
		t.Errorf("defaults: mode %q rules %v", c.Mode, c.MonitorRules)
	}
}

func TestManagedFileLayer(t *testing.T) {
	const user, managed = "/u/config.yml", "/m/zaslon-managed.yml"
	tests := []struct {
		name     string
		files    map[string]string
		env      map[string]string
		wantMode string
		locked   bool
		wantErr  bool
	}{
		{"managed wins over the user file", map[string]string{user: "mode: monitor\n", managed: "mode: enforce\nlock: true\n"}, nil, "enforce", true, false},
		{"managed wins over the environment", map[string]string{managed: "mode: enforce\n"}, map[string]string{"ZASLON_MODE": "monitor"}, "enforce", false, false},
		{"a key the managed file leaves alone stays", map[string]string{user: "mode: monitor\n", managed: "preset: strict\n"}, nil, "monitor", false, false},
		{"no managed file", map[string]string{user: "mode: monitor\n"}, nil, "monitor", false, false},
		{"lock in the user file is an unknown key", map[string]string{user: "lock: true\n"}, nil, "", false, true},
		{"lock must be a bool", map[string]string{managed: "lock: yes please\n"}, nil, "", false, true},
		{"unknown managed key", map[string]string{managed: "bogus: 1\n"}, nil, "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := newMem(tt.files)
			res, err := Resolve(Sources{FS: fsys, Path: user, ManagedPath: managed, Getenv: func(k string) string { return tt.env[k] }})
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if res.Config.Mode != tt.wantMode || res.Locked() != tt.locked {
				t.Errorf("mode %q locked %v, want %q %v", res.Config.Mode, res.Locked(), tt.wantMode, tt.locked)
			}
		})
	}
}
