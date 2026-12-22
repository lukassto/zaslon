package conf

import (
	"errors"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	c, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Popup.WaitSeconds != 300 || c.Popup.ReminderMaxMinutes != 0 || c.Popup.Countdown != CountdownAlways || !c.Popup.Reminder || !c.Popup.OpenSession || c.Popup.ReturnAnswer != "none" || c.Popup.SoundWaitSeconds != 10 {
		t.Errorf("popup defaults: %+v", c.Popup)
	}
	if c.Learn.Enabled || c.Learn.MatchTimeoutMS != 200 || c.Learn.ApplyTimeoutMS != 5000 {
		t.Errorf("learning must be off by default: %+v", c.Learn)
	}
	if c.Popup.NotifyOnWindowAllow || !c.Popup.NotifyOnProjectAllow {
		t.Errorf("notification defaults: %+v", c.Popup)
	}
	if len(c.Windows.OptionsMinutes) != 1 || c.Windows.OptionsMinutes[0] != 60 || c.Windows.MaxMinutes != MaxWindowMinutes || c.Windows.ProjectMinutes != 60 {
		t.Errorf("window defaults: %+v", c.Windows)
	}
	if c.Shape.BashTool != "Bash" || c.Shape.MCPPrefix != "mcp__" || c.Hosts.Apps["vscode"].Name != "VS Code" || c.Hosts.BundleEnv != "__CFBundleIdentifier" {
		t.Errorf("shape and host defaults: %+v %+v", c.Shape, c.Hosts)
	}
	if len(c.Learn.EnvPass) == 0 || c.Display.MaxOutsidePaths < 1 || len(c.Diagnostics.ProbeMS) == 0 {
		t.Errorf("tables are empty: %+v", c)
	}
}

func TestDefaultsStayInsideTheCeilings(t *testing.T) {
	c, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Popup.WaitSeconds > MaxPopupSeconds || c.Popup.ReminderMaxMinutes > MaxReminderMinutes || c.Learn.MatchTimeoutMS > MaxMatchMS ||
		c.Learn.ApplyTimeoutMS > MaxApplyMS || c.Windows.MaxMinutes > MaxWindowMinutes || c.Windows.ProjectMaxMinutes > MaxWindowMinutes {
		t.Errorf("a default is above its safety ceiling: %+v", c)
	}
}

func TestUserValuesOverrideAndTheRestStays(t *testing.T) {
	c, err := Load([]byte("[popup]\nwait_seconds = 30\nreturn_answer = \"once\"\n[learn]\nenabled = true\n[windows]\noptions_minutes = [15, 60]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Popup.WaitSeconds != 30 || c.Popup.ReturnAnswer != "once" || !c.Learn.Enabled || len(c.Windows.OptionsMinutes) != 2 {
		t.Errorf("user values lost: %+v", c)
	}
	if c.Popup.ReminderMaxMinutes != 0 || c.Learn.MatchTimeoutMS != 200 || c.Shape.BashTool != "Bash" {
		t.Errorf("a value the user did not set changed: %+v", c)
	}
}

func TestLimitsAreAcceptedAndOneBeyondFailsClosed(t *testing.T) {
	tests := []struct {
		name, key, table string
		ok, bad          string
	}{
		{"wait", "wait_seconds", "popup", "300", "301"},
		{"wait low", "wait_seconds", "popup", "1", "0"},
		{"reminder", "reminder_max_minutes", "popup", "120", "121"},
		{"reminder unlimited", "reminder_max_minutes", "popup", "0", "-1"},
		{"countdown", "countdown", "popup", `"last"`, `"sometimes"`},
		{"action timeout", "action_timeout_ms", "hosts", "30000", "30001"},
		{"first line grace", "first_line_grace_seconds", "popup", "60", "61"},
		{"start wait", "start_wait_seconds", "popup", "120", "0"},
		{"hook margin", "hook_timeout_margin_seconds", "popup", "120", "121"},
		{"stderr chars", "log_stderr_chars", "popup", "2000", "2001"},
		{"sound wait", "sound_wait_seconds", "popup", "60", "0"},
		{"stack max", "stack_max", "popup", "20", "0"},
		{"stack stale", "stack_stale_minutes", "popup", "10080", "0"},
		{"run history", "run_history", "diagnostics", "1000", "0"},
		{"doctor runs", "doctor_runs", "diagnostics", "50", "51"},
		{"match timeout", "match_timeout_ms", "learn", "2000", "2001"},
		{"apply timeout", "apply_timeout_ms", "learn", "30000", "30001"},
		{"probe timeout", "probe_timeout_seconds", "diagnostics", "60", "61"},
		{"input log", "input_log_max", "diagnostics", "100000", "100001"},
		{"outside paths", "max_outside_paths", "display", "10", "11"},
		{"max minutes", "max_minutes", "windows", "480", "481"},
		{"project max", "project_max_minutes", "windows", "480", "481"},
		{"negative", "wait_seconds", "popup", "60", "-5"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load([]byte("[" + tc.table + "]\n" + tc.key + " = " + tc.ok + "\n")); err != nil {
				t.Errorf("%s = %s refused: %v", tc.key, tc.ok, err)
			}
			c, err := Load([]byte("[" + tc.table + "]\n" + tc.key + " = " + tc.bad + "\n"))
			if !errors.Is(err, ErrConfig) {
				t.Errorf("%s = %s accepted: %v", tc.key, tc.bad, err)
			}
			if (c.Popup != Popup{}) || c.Shape.BashTool != "" {
				t.Errorf("a refused configuration returned values: %+v", c.Popup)
			}
		})
	}
}

func TestInvalidConfigurationsFailClosed(t *testing.T) {
	tests := map[string]string{
		"return answer typo":      "[popup]\nreturn_answer = \"allow\"\n",
		"return answer empty":     "[popup]\nreturn_answer = \"\"\n",
		"probe not ascending":     "[diagnostics]\nprobe_ms = [750, 250]\n",
		"probe zero":              "[diagnostics]\nprobe_ms = [0, 250]\n",
		"probe too many":          "[diagnostics]\nprobe_ms = [1,2,3,4,5,6,7,8,9]\n",
		"head and tail too big":   "[display]\nhead_chars = 3000\ntail_chars = 3000\n",
		"head zero":               "[display]\nhead_chars = 0\n",
		"path chars too small":    "[display]\npath_max_chars = 3\n",
		"command view typo":       "[display]\ncommand = \"short\"\n",
		"no collapsed lines":      "[display]\ncode_collapsed_lines = 0\n",
		"review min lines one":    "[display]\nreview_min_lines = 1\n",
		"review header too short": "[display]\nreview_header_chars = 5\n",
		"three window options":    "[windows]\noptions_minutes = [5, 15, 60]\n",
		"option above max":        "[windows]\nmax_minutes = 30\noptions_minutes = [60]\n",
		"option zero":             "[windows]\noptions_minutes = [0]\n",
		"project above its max":   "[windows]\nproject_minutes = 120\nproject_max_minutes = 60\n",
		"two problems at once":    "[popup]\nwait_seconds = 0\nreturn_answer = \"x\"\n",
		"wrong type":              "[popup]\nwait_seconds = \"60\"\n",
		"table for scalar":        "popup = 1\n",
		"broken toml":             "[popup\nwait_seconds = 60\n",
		"duplicate key":           "[popup]\nwait_seconds = 60\nwait_seconds = 61\n",
		"binary noise":            "\x00\x01\x02",
		"learn timeout too large": "[learn]\nmatch_timeout_ms = 999999\n",
		"countdown typo":          "[popup]\ncountdown = \"on\"\n",
		"countdown empty":         "[popup]\ncountdown = \"\"\n",
		"removed hosts names":     "[hosts.names]\nvscode = \"x\"\n",
	}
	for name, user := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Load([]byte(user)); !errors.Is(err, ErrConfig) {
				t.Errorf("accepted: %v", err)
			}
		})
	}
}

func TestUnknownKeysAreRefusedAndNamed(t *testing.T) {
	tests := map[string]struct{ user, key string }{
		"top level":      {"bogus = 1\n", "bogus"},
		"in popup":       {"[popup]\nwait_second = 60\n", "popup.wait_second"},
		"in learn":       {"[learn]\nzaslon_path = \"/x\"\n", "learn.zaslon_path"},
		"unknown table":  {"[review]\nenabled = true\n", "review"},
		"removed key":    {"[popup]\nlist_timeout_ms = 1\n", "popup.list_timeout_ms"},
		"in map section": {"[windows]\nextra = 1\n", "windows.extra"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load([]byte(tc.user))
			if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("error %v does not name %q", err, tc.key)
			}
		})
	}
}

func TestEmptyAndBlankUserFilesGiveTheDefaults(t *testing.T) {
	want, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"", "\n", "  \t\n", "# only a comment\n"} {
		got, err := Load([]byte(user))
		if err != nil || got.Popup != want.Popup || got.Learn.Enabled != want.Learn.Enabled {
			t.Errorf("%q: %v %+v", user, err, got.Popup)
		}
	}
}
