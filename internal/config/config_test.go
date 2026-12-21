package config

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/settings"
)

const cfgPath = "/cfg/zaslon/config.yml"

func TestDefaultsAreValid(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if c.Preset != "balanced" || c.Hook.EmitAllow || c.Update.Check || c.Notify.Command != "" || c.Notify.Bell {
		t.Errorf("unexpected defaults: %+v", c)
	}
	if c.HookTimeout().Seconds() != 2 || c.VersionTimeout().Seconds() != 2 {
		t.Errorf("durations: %v %v", c.HookTimeout(), c.VersionTimeout())
	}
}

// The embedded defaults repeat values that other packages own, so a drift
// between them fails here instead of in the field.
func TestDefaultsMatchOtherPackages(t *testing.T) {
	c, _ := Defaults()
	if c.Host.Matcher != settings.Matcher {
		t.Errorf("host.matcher = %q, settings.Matcher = %q", c.Host.Matcher, settings.Matcher)
	}
	if c.Host.TimeoutSeconds != settings.DefaultTimeoutSeconds {
		t.Errorf("host.timeout_seconds = %d", c.Host.TimeoutSeconds)
	}
	if c.Doctor.MinClaudeVersion != settings.MinOnFailureVersion {
		t.Errorf("doctor.min_claude_version = %q", c.Doctor.MinClaudeVersion)
	}
	if MaxHookInput != hook.MaxInputBytes || c.Hook.MaxInputBytes != hook.MaxInputBytes {
		t.Errorf("hook input cap %d vs hook.MaxInputBytes %d", c.Hook.MaxInputBytes, hook.MaxInputBytes)
	}
	if c.HookTimeout() != hook.DefaultTimeout {
		t.Errorf("hook.timeout = %v", c.HookTimeout())
	}
}

func TestEveryKeyHasDefaultAndEnv(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Keys() {
		if !strings.HasPrefix(k.Env, "ZASLON_") || seen[k.Env] {
			t.Errorf("bad or duplicate env name %q for %s", k.Env, k.Name)
		}
		seen[k.Env] = true
		if _, ok := Lookup(k.Name); !ok {
			t.Errorf("Lookup(%q) failed", k.Name)
		}
	}
	// The environment names that hook and taint already read must not drift.
	for _, want := range []string{"ZASLON_HOOK_TIMEOUT", "ZASLON_STATE_DIR", "ZASLON_AUDIT_FILE"} {
		if !seen[want] {
			t.Errorf("missing env name %s", want)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup found an unknown key")
	}
}

func TestPrecedence(t *testing.T) {
	file := "preset: strict\nhook:\n  timeout: 3s\n  max_input_bytes: 4096\nnotify:\n  bell: true\n"
	tests := []struct {
		name  string
		file  string
		env   map[string]string
		flags map[string]string
		key   string
		want  string
		from  Origin
	}{
		{"default only", "", nil, nil, "preset", "balanced", OriginDefault},
		{"file beats default", file, nil, nil, "preset", "strict", OriginFile},
		{"env beats file", file, map[string]string{"ZASLON_PRESET": "guardrails"}, nil, "preset", "guardrails", OriginEnv},
		{"flag beats env", file, map[string]string{"ZASLON_PRESET": "guardrails"}, map[string]string{"preset": "balanced"}, "preset", "balanced", OriginFlag},
		{"untouched key stays default", file, nil, nil, "audit.retention_days", "90", OriginDefault},
		{"nested file key", file, nil, nil, "hook.timeout", "3s", OriginFile},
		{"env on nested key", file, map[string]string{"ZASLON_HOOK_TIMEOUT": "5s"}, nil, "hook.timeout", "5s", OriginEnv},
		{"flag on a key the file does not set", "", nil, map[string]string{"update.check": "true"}, "update.check", "true", OriginFlag},
		{"list from env", "", map[string]string{"ZASLON_AGENT_ENV_VARS": "A, B"}, nil, "agent.env_vars", "A,B", OriginEnv},
		{"notify events default", "", nil, nil, "notify.on", "ask,deny", OriginDefault},
		{"notify events from the file", "notify:\n  on: [redaction]\n", nil, nil, "notify.on", "redaction", OriginFile},
		{"no notify event at all is allowed", "notify:\n  on: []\n", nil, nil, "notify.on", "", OriginFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{}
			if tt.file != "" {
				files[cfgPath] = tt.file
			}
			res, err := Resolve(Sources{FS: newMem(files), Path: cfgPath, Getenv: env(tt.env), Flags: tt.flags})
			if err != nil {
				t.Fatal(err)
			}
			k, _ := Lookup(tt.key)
			if got := k.Get(res.Config); got != tt.want {
				t.Errorf("%s = %q, want %q", tt.key, got, tt.want)
			}
			if res.Origins[tt.key] != tt.from {
				t.Errorf("origin = %q, want %q", res.Origins[tt.key], tt.from)
			}
			if res.FileExists != (tt.file != "") {
				t.Errorf("FileExists = %v", res.FileExists)
			}
		})
	}
}

func TestRows(t *testing.T) {
	res, err := Resolve(Sources{})
	if err != nil {
		t.Fatal(err)
	}
	rows := res.Rows()
	if len(rows) != len(Keys()) || rows[0].Key != "preset" || rows[0].Origin != OriginDefault {
		t.Errorf("rows = %+v", rows[:1])
	}
}

func TestResolveErrorsNameTheKey(t *testing.T) {
	tests := []struct {
		name  string
		file  string
		env   map[string]string
		flags map[string]string
		key   string
		code  string
	}{
		{"unknown top key", "bogus: 1\n", nil, nil, "bogus", CodeUnknownKey},
		{"unknown nested key", "hook:\n  speed: 1\n", nil, nil, "hook.speed", CodeUnknownKey},
		{"string where bool", "update:\n  check: \"yes\"\n", nil, nil, "update.check", CodeWrongType},
		{"bool where string", "preset: true\n", nil, nil, "preset", CodeWrongType},
		{"string where int", "audit:\n  retention_days: many\n", nil, nil, "audit.retention_days", CodeWrongType},
		{"scalar where list", "agent:\n  env_vars: CLAUDECODE\n", nil, nil, "agent.env_vars", CodeWrongType},
		{"number in list", "agent:\n  env_vars: [1]\n", nil, nil, "agent.env_vars", CodeWrongType},
		{"scalar where section", "hook: 3\n", nil, nil, "hook", CodeWrongType},
		{"mapping where scalar", "preset:\n  a: b\n", nil, nil, "preset", CodeWrongType},
		{"bad enum", "preset: loose\n", nil, nil, "preset", CodeBadValue},
		{"bad duration", "hook:\n  timeout: soon\n", nil, nil, "hook.timeout", CodeOutOfRange},
		{"duration too long", "hook:\n  timeout: 1h\n", nil, nil, "hook.timeout", CodeOutOfRange},
		{"input cap too high", "hook:\n  max_input_bytes: 99999999\n", nil, nil, "hook.max_input_bytes", CodeOutOfRange},
		{"unknown command view", "hook:\n  command_view: brief\n", nil, nil, "hook.command_view", CodeBadValue},
		{"summary too short", "hook:\n  summary_max_chars: 10\n", nil, nil, "hook.summary_max_chars", CodeOutOfRange},
		{"relative state dir", "state:\n  dir: rel\n", nil, nil, "state.dir", CodeNotAbs},
		{"relative notify command", "notify:\n  command: beep\n", nil, nil, "notify.command", CodeNotAbs},
		{"unknown notify event", "notify:\n  on: [ask, sms]\n", nil, nil, "notify.on", CodeBadName},
		{"notify event with the wrong case", "notify:\n  on: [Redaction]\n", nil, nil, "notify.on", CodeBadName},
		{"http update url", "update:\n  url: http://x.example/\n", nil, nil, "update.url", CodeBadURL},
		{"bad regexp", "host:\n  matcher: \"^(Bash\"\n", nil, nil, "host.matcher", CodeBadRegexp},
		{"bad version", "doctor:\n  min_claude_version: \"2.1\"\n", nil, nil, "doctor.min_claude_version", CodeBadValue},
		{"empty list", "agent:\n  env_vars: []\n", nil, nil, "agent.env_vars", CodeEmptyList},
		{"bad list item", "doctor:\n  required_tools: [\"a b\"]\n", nil, nil, "doctor.required_tools", CodeBadName},
		{"env bad bool", "", map[string]string{"ZASLON_UPDATE_CHECK": "maybe"}, nil, "update.check", CodeBadBool},
		{"env bad int", "", map[string]string{"ZASLON_SCAN_MAX_BYTES": "x"}, nil, "scan.max_bytes", CodeBadInt},
		{"blast budget too long", "blast:\n  budget: 5s\n", nil, nil, "blast.budget", CodeOutOfRange},
		{"blast entries zero", "blast:\n  max_entries: 0\n", nil, nil, "blast.max_entries", CodeOutOfRange},
		{"blast git cap too large", "blast:\n  git_cap: 99999999\n", nil, nil, "blast.git_cap", CodeOutOfRange},
		{"denied path window too short", "taint:\n  denied_path_window: 10s\n", nil, nil, "taint.denied_path_window", CodeOutOfRange},
		{"decay too short", "taint:\n  decay: 1m\n", nil, nil, "taint.decay", CodeOutOfRange},
		{"decay too long", "taint:\n  decay: 48h\n", nil, nil, "taint.decay", CodeOutOfRange},
		{"decay not a duration", "taint:\n  decay: never\n", nil, nil, "taint.decay", CodeOutOfRange},
		{"denied path window too long", "taint:\n  denied_path_window: 48h\n", nil, nil, "taint.denied_path_window", CodeOutOfRange},
		{"denied path window not a duration", "taint:\n  denied_path_window: soon\n", nil, nil, "taint.denied_path_window", CodeOutOfRange},
		{"flag unknown key", "", nil, map[string]string{"nope": "1"}, "nope", CodeUnknownKey},
		{"flag bad value", "", nil, map[string]string{"preset": "x"}, "preset", CodeBadValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{}
			if tt.file != "" {
				files[cfgPath] = tt.file
			}
			_, err := Resolve(Sources{FS: newMem(files), Path: cfgPath, Getenv: env(tt.env), Flags: tt.flags})
			var ke *KeyError
			if !errors.As(err, &ke) {
				t.Fatalf("err = %v, want a KeyError", err)
			}
			if ke.Key != tt.key || ke.Code != tt.code {
				t.Errorf("got key %q code %q, want %q %q", ke.Key, ke.Code, tt.key, tt.code)
			}
			if !strings.Contains(ke.Error(), tt.key) {
				t.Errorf("Error() %q does not name the key", ke.Error())
			}
		})
	}
}

func TestResolveFileProblems(t *testing.T) {
	m := newMem(map[string]string{cfgPath: "preset: [unclosed\n"})
	_, err := Resolve(Sources{FS: m, Path: cfgPath})
	var ke *KeyError
	if !errors.As(err, &ke) || ke.Code != CodeBadFile {
		t.Errorf("syntax error: %v", err)
	}
	m = newMem(map[string]string{cfgPath: strings.Repeat("#", maxFileBytes+1)})
	if _, err := Resolve(Sources{FS: m, Path: cfgPath}); !errors.As(err, &ke) || ke.Code != CodeBadFile {
		t.Errorf("oversize: %v", err)
	}
	m = &memFS{files: map[string][]byte{}, err: fs.ErrPermission}
	if _, err := Resolve(Sources{FS: m, Path: cfgPath}); !errors.As(err, &ke) || ke.Code != CodeBadFile {
		t.Errorf("unreadable: %v", err)
	}
	m = newMem(map[string]string{cfgPath: "- a\n- b\n"})
	if _, err := Resolve(Sources{FS: m, Path: cfgPath}); !errors.As(err, &ke) || ke.Code != CodeWrongType {
		t.Errorf("list at top: %v", err)
	}
	if _, err := Resolve(Sources{FS: newMem(map[string]string{cfgPath: ""}), Path: cfgPath}); err != nil {
		t.Errorf("empty file: %v", err)
	}
}

func TestSetInFile(t *testing.T) {
	existing := "# my settings\npreset: strict # keep\nhook:\n  timeout: 3s\n"
	tests := []struct {
		name, data, key, raw string
		want                 []string
	}{
		{"new file", "", "update.check", "true", []string{"update:", "check: true"}},
		{"replace keeps comments", existing, "preset", "guardrails", []string{"# my settings", "# keep", "guardrails", "timeout: 3s"}},
		{"add nested", existing, "hook.max_input_bytes", "4096", []string{"max_input_bytes: 4096", "timeout: 3s"}},
		{"list", "", "agent.env_vars", "A,B", []string{"- A", "- B"}},
		{"string that looks like a number", "", "doctor.claude_command", "1234", []string{`"1234"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, _ := Lookup(tt.key)
			out, err := SetInFile([]byte(tt.data), k, tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			if _, err := Resolve(Sources{FS: newMem(map[string]string{cfgPath: string(out)}), Path: cfgPath}); err != nil {
				t.Errorf("written file does not load: %v", err)
			}
		})
	}
}

func TestSetInFileRejects(t *testing.T) {
	k, _ := Lookup("preset")
	if _, err := SetInFile(nil, k, "loose"); err == nil {
		t.Error("invalid value accepted")
	}
	if _, err := SetInFile([]byte("- a\n"), k, "strict"); err == nil {
		t.Error("list document accepted")
	}
	if _, err := SetInFile([]byte("preset: [x\n"), k, "strict"); err == nil {
		t.Error("broken yaml accepted")
	}
	if _, err := SetInFile([]byte("bogus: 1\n"), k, "strict"); err == nil {
		t.Error("file with an unknown key accepted")
	}
}

func TestKeySetKeepsConfigOnError(t *testing.T) {
	c, _ := Defaults()
	k, _ := Lookup("scan.max_bytes")
	if err := k.Set(&c, "0"); err == nil || c.Scan.MaxBytes != 4194304 {
		t.Errorf("err %v, value %d", err, c.Scan.MaxBytes)
	}
	if err := k.Set(&c, "100"); err != nil || c.Scan.MaxBytes != 100 {
		t.Errorf("err %v, value %d", err, c.Scan.MaxBytes)
	}
}

func FuzzResolveFile(f *testing.F) {
	f.Add([]byte("preset: strict\n"))
	f.Add([]byte("hook: {timeout: 1s}\n"))
	f.Add([]byte("a: &x [*x]\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := Resolve(Sources{FS: newMem(map[string]string{cfgPath: string(data)}), Path: cfgPath})
		if err == nil {
			if verr := Validate(res.Config); verr != nil {
				t.Fatalf("Resolve accepted an invalid config: %v", verr)
			}
		}
	})
}

func TestEveryPresetHasAnOverlay(t *testing.T) {
	k, _ := Lookup("preset")
	for _, name := range []string{"strict", "balanced", "guardrails"} {
		if _, err := PresetOverlay(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		c, _ := Defaults()
		if err := k.Set(&c, name); err != nil {
			t.Errorf("%s is not an accepted preset: %v", name, err)
		}
	}
	if _, err := PresetOverlay("loose"); err == nil {
		t.Error("unknown preset accepted")
	}
	if _, err := PresetOverlay(""); err == nil {
		t.Error("empty preset accepted")
	}
}

func TestTaintDecay(t *testing.T) {
	tests := []struct {
		name, file string
		want       time.Duration
	}{
		{"default", "", 30 * time.Minute},
		{"zero turns decay off", "taint:\n  decay: \"0\"\n", 0},
		{"lower bound", "taint:\n  decay: 5m\n", 5 * time.Minute},
		{"upper bound", "taint:\n  decay: 24h\n", 24 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{}
			if tt.file != "" {
				files[cfgPath] = tt.file
			}
			res, err := Resolve(Sources{FS: newMem(files), Path: cfgPath, Getenv: env(nil)})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Config.TaintDecay(); got != tt.want {
				t.Errorf("TaintDecay() = %v, want %v", got, tt.want)
			}
		})
	}
}
