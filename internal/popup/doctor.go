package popup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/guard"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/sound"
	"github.com/lukassto/zaslon/internal/popup/store"
	"github.com/lukassto/zaslon/internal/popup/text"
	"github.com/lukassto/zaslon/internal/popup/window"
)

const (
	dryRunTimeout = 20 * time.Second
	dryRunOutput  = "dry"
	sampleLearnID = "00000000"
)

// Check is one doctor result.
type Check struct {
	Name, Detail string
	OK           bool
}

func good(name, detail string) Check { return Check{name, detail, true} }
func bad(name, detail string) Check  { return Check{name, detail, false} }

// Doctor runs `doctor` and `doctor --sound`. It never opens a window.
func (a *App) Doctor(args []string) int {
	m := a.m
	switch {
	case slices.Equal(args, []string{"--sound"}):
		fmt.Fprintln(a.env.Stdout, m.T("doctor_sound_notice"))
		return a.printChecks(a.soundChecks())
	case len(args) == 0:
		return a.printChecks(a.checks())
	}
	fmt.Fprintln(a.env.Stderr, m.T("cli_usage"))
	return ExitUsage
}

func (a *App) printChecks(checks []Check) int {
	failed := 0
	for _, c := range checks {
		key := "doctor_ok"
		if !c.OK {
			key, failed = "doctor_fail", failed+1
		}
		fmt.Fprintln(a.env.Stdout, text.Neutralise(a.m.T(key, "name", c.Name, "detail", c.Detail)))
	}
	if failed > 0 {
		fmt.Fprintln(a.env.Stdout, a.m.T("doctor_summary_fail", "count", strconv.Itoa(failed)))
		return ExitFailure
	}
	fmt.Fprintln(a.env.Stdout, a.m.T("doctor_summary_ok"))
	return ExitOK
}

// load reads the configuration and the tokens; a failure becomes a failed
// check and the packaged defaults carry on.
func (a *App) load() (conf.Config, *look.Tokens, Check) {
	m := a.m
	cfg, cerr := a.loadConfig()
	tok, terr := look.Load(readUser(a.env.StateDir, UserTokens))
	if cerr != nil || terr != nil {
		err := cerr
		if err == nil {
			err = terr
		}
		cfg, _ = conf.Load(nil)
		tok, _ = look.Load(nil)
		return cfg, tok, bad(m.T("doctor_config"), m.T("doctor_config_failed", "reason", clip(err.Error())))
	}
	return cfg, tok, good(m.T("doctor_config"), m.T("doctor_config_ok"))
}

func (a *App) planner(tok *look.Tokens) sound.Planner {
	return sound.Planner{Dir: a.env.StateDir, Sound: tok.Sound, Clock: a.env.clock, SystemSounds: sound.SystemSounds}
}

func (a *App) soundChecks() []Check {
	cfg, tok, loaded := a.load()
	handle, report := sound.Start(a.planner(tok).Next(true), a.env.player(), a.env.afplay())
	wait := time.Duration(cfg.Popup.SoundWaitSeconds) * time.Second
	sound.Finish(report, handle, wait)
	sound.ReadSystemVolume(report, a.env.process(), a.env.osascript(), time.Duration(cfg.Diagnostics.ProbeTimeoutSeconds)*time.Second)
	return []Check{loaded, a.soundCheck(report, cfg.Popup.SoundWaitSeconds)}
}

// soundCheck says whether afplay played the sound; only a person can tell whether it was heard.
func (a *App) soundCheck(r *sound.Report, waitSeconds int) Check {
	m, name := a.m, a.m.T("doctor_sound_play")
	system := m.T("doctor_sound_system_volume", "volume", orUnknown(m, r.SystemOutputVol), "muted", orUnknown(m, r.SystemMuted))
	switch {
	case !r.Attempted:
		return bad(name, m.T("doctor_sound_not_played", "reason", r.Skipped, "system", system))
	case r.StartError != "":
		return bad(name, m.T("doctor_sound_start_failed", "reason", r.StartError))
	case r.ExitCode == nil:
		return bad(name, m.T("doctor_sound_hung", "seconds", strconv.Itoa(waitSeconds)))
	}
	detail := m.T("doctor_sound_played", "path", r.Path, "volume", fmt.Sprint(r.Volume), "code", strconv.Itoa(*r.ExitCode), "ms", strconv.Itoa(*r.ElapsedMS), "system", system)
	return Check{Name: name, Detail: detail, OK: *r.ExitCode == 0 && !r.Muted()}
}

func orUnknown[T any](m text.Catalog, v *T) string {
	if v == nil {
		return m.T("unknown_value")
	}
	return fmt.Sprint(*v)
}

func (a *App) checks() []Check {
	cfg, tok, loaded := a.load()
	checks := []Check{loaded}
	osa := a.checkOsascript()
	checks = append(checks, osa)
	if osa.OK {
		checks = append(checks, a.checkScript(cfg, tok))
	}
	return append(checks, a.checkLearn(cfg), a.checkSounds(tok), a.checkMark(tok), a.checkNotifier(), a.checkHookTimeout(cfg), a.checkEvents(), a.checkState(), a.lastRun(), a.recentRuns(cfg))
}

func (a *App) checkOsascript() Check {
	m, path := a.m, a.env.osascript()
	info, err := os.Stat(path)
	if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
		return good(m.T("doctor_osascript"), m.T("doctor_osascript_found", "path", path))
	}
	return bad(m.T("doctor_osascript"), m.T("doctor_osascript_missing", "path", path))
}

func (a *App) sampleRequest() present.Request {
	m := a.m
	title := m.T("doctor_sample_title")
	return present.Request{
		Brand: m.T("brand"), Chip: m.T("chip"), Project: title,
		PathName: m.T("home_marker"), PathFull: m.T("home_marker"), Ellipsis: m.T("path_cut_marker"), Sentence: title,
		Checks: []string{}, MoreLines: m.T("more_lines"), ReasonLabel: m.T("reason_label"), Reason: m.T("reason_none"),
		Buttons: []present.Button{
			{Label: m.T("button_deny"), Kind: present.KindDeny, Keys: []string{m.T("key_esc")}},
			{Label: m.T("button_once"), Kind: present.KindAllowOnce, Keys: []string{m.T("key_cmd_return")}},
		},
		FooterTimeout: m.T("footer_timeout", "host", m.T("host_unknown")), FooterFixed: m.T("footer_timeout", "host", m.T("host_unknown"), "time", m.Wait(1)),
		FooterClick: m.T("footer_click_first"), Countdown: conf.CountdownAlways, Reminder: true,
		ReminderTitle: m.T("reminder_title_unknown"), ReminderText: m.T("reminder_text"),
		CloseLabel: m.T("close_label"), CloseKeys: []string{}, OpenLabel: m.T("open_session_label"), OpenKeys: []string{},
		Open: &hosts.Open{Kind: conf.LabelSession, Steps: [][]string{{"/usr/bin/true"}}, Env: map[string]string{}, TimeoutMS: 1}, Learn: a.sampleLearn(),
	}
}

// sampleLearn is an inert suggestion row: it has no real id, and the dry run
// wires no guard to it, so a click can only fail.
func (a *App) sampleLearn() *present.LearnRow {
	row := present.NewPresenter(a.m, conf.Config{}, "").LearnRow(guard.Suggestion{ID: sampleLearnID, Shape: a.m.T("doctor_sample_title"), Project: a.m.T("home_marker"), Runs: 3, DistinctDays: 3, SuggestedLifetimeSeconds: 14 * 86400})
	return &row
}

func (a *App) checkScript(cfg conf.Config, tok *look.Tokens) Check {
	m, name := a.m, a.m.T("doctor_script")
	req := a.sampleRequest()
	payload, err := window.BuildPayload(req, window.NewStyle(cfg, tok, nil), cfg.Popup.WaitSeconds, true)
	script, serr := window.ScriptPath(a.env.StateDir)
	if err != nil || serr != nil {
		return bad(name, m.T("doctor_script_unreachable", "reason", "script or payload"))
	}
	raw, _ := json.Marshal(payload)
	res, rerr := a.env.process()([]string{a.env.osascript(), "-l", "JavaScript", script, string(raw)}, dryRunTimeout)
	if rerr != nil {
		return bad(name, m.T("doctor_script_unreachable", "reason", clip(rerr.Error())))
	}
	if res.Code == 0 && strings.TrimSpace(res.Stdout) == dryRunOutput {
		return good(name, m.T("doctor_script_ok"))
	}
	out := res.Stderr
	if out == "" {
		out = res.Stdout
	}
	return bad(name, m.T("doctor_script_failed", "code", strconv.Itoa(res.Code), "text", window.CleanStderr(out, req, string(raw), cfg.Popup.LogStderrChars)))
}

func (a *App) checkLearn(cfg conf.Config) Check {
	m, name := a.m, a.m.T("doctor_learn")
	if !cfg.Learn.Enabled || a.env.Matcher == nil {
		return good(name, m.T("doctor_learn_off"))
	}
	probe, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "true"}, "cwd": "/", "session_id": "doctor"})
	budget := time.Duration(cfg.Learn.MatchTimeoutMS) * time.Millisecond
	r := guard.Match(a.env.Matcher, probe, budget, a.env.Now)
	facts := []string{"version", a.env.Binary, "path", a.env.Binary, "budget", strconv.Itoa(cfg.Learn.MatchTimeoutMS)}
	switch r.State {
	case guard.StateNoMatch, guard.StateOffered:
		return good(name, m.T("doctor_learn_ok", append(facts, "ms", strconv.Itoa(r.MS))...))
	case guard.StateTimeout:
		return bad(name, m.T("doctor_learn_slow", facts...))
	}
	return bad(name, m.T("doctor_learn_bad", append(facts, "why", r.State)...))
}

func (a *App) checkSounds(tok *look.Tokens) Check {
	m, name := a.m, a.m.T("doctor_sound")
	var names []string
	for _, n := range tok.Sound.Files {
		if n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return good(name, m.T("doctor_sound_silent"))
	}
	pl := a.planner(tok)
	var problems, goods []string
	for _, n := range names {
		switch p := a.soundProblem(pl, n); {
		case p != "":
			problems = append(problems, m.T("doctor_sound_bad", "name", n, "problem", p))
		case !sound.IsFileName(n):
			goods = append(goods, m.T("doctor_sound_system", "name", n))
		default:
			goods = append(goods, m.T("doctor_sound_file", "name", n))
		}
	}
	if len(problems) > 0 {
		return bad(name, strings.Join(problems, "; "))
	}
	return good(name, strings.Join(goods, "; "))
}

func (a *App) soundProblem(pl sound.Planner, name string) string {
	m := a.m
	path := pl.File(name)
	switch {
	case path == "" && !sound.IsFileName(name):
		return m.T("doctor_sound_no_system")
	case path == "":
		return m.T("doctor_sound_missing_file")
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the configured sound file, read to check its header
	switch {
	case err != nil:
		return m.T("doctor_sound_unreadable")
	case strings.EqualFold(filepath.Ext(path), ".wav") && !isWav(raw):
		return m.T("doctor_sound_not_wav")
	}
	return ""
}

func (a *App) checkMark(tok *look.Tokens) Check {
	m, name := a.m, a.m.T("doctor_mark")
	if p := look.MarkProblem(tok, look.MarkSVG()); p != "" {
		return bad(name, m.T("doctor_mark_bad", "path", look.MarkFile, "problem", p))
	}
	return good(name, m.T("doctor_mark_ok", "path", look.MarkFile))
}

func (a *App) checkEvents() Check {
	m, name := a.m, a.m.T("doctor_events")
	count, age := store.NewEvents(a.env.StateDir, a.env.clock).Summary()
	if count == 0 {
		return good(name, m.T("doctor_events_none"))
	}
	return good(name, m.T("doctor_events_some", "count", strconv.Itoa(count), "seconds", strconv.Itoa(int(age))))
}

func (a *App) checkState() Check {
	m, name, dir := a.m, a.m.T("doctor_state"), a.env.StateDir
	info, err := os.Lstat(dir)
	switch {
	case os.IsNotExist(err):
		return good(name, m.T("doctor_state_new", "path", dir))
	case err != nil:
		return bad(name, "state error")
	}
	if p := a.stateProblem(info, dir); p != "" {
		return bad(name, p)
	}
	return good(name, m.T("doctor_state_ok", "path", dir))
}

func (a *App) stateProblem(info os.FileInfo, dir string) string {
	m := a.m
	if !store.OwnedByUser(info) {
		return m.T("doctor_state_owner", "path", dir)
	}
	if mode := info.Mode().Perm(); mode&store.GroupOther != 0 {
		return m.T("doctor_state_mode", "path", dir, "mode", fmt.Sprintf("%04o", mode))
	}
	for _, f := range []string{store.WindowsFile, store.LogFile, sound.StateFile} {
		if fi, err := os.Lstat(filepath.Join(dir, f)); err == nil && fi.Mode().Perm()&store.GroupOther != 0 {
			return m.T("doctor_file_mode", "name", f, "mode", fmt.Sprintf("%04o", fi.Mode().Perm()))
		}
	}
	return ""
}

func (a *App) lastRun() Check {
	m, name := a.m, a.m.T("doctor_last")
	rec, ok := store.ReadRun(a.env.StateDir)
	if !ok {
		return good(name, m.T("doctor_last_none"))
	}
	f := func(k string) string {
		if v := rec[k]; v != nil {
			return fmt.Sprint(v)
		}
		return "none"
	}
	return good(name, m.T("doctor_last_info", "reason", f("reason"), "time", f("timestamp"), "button", f("button_index"), "code", f("osascript_exit_code"), "ms", f("elapsed_ms")))
}

// recentRuns lists the newest runs of the history, so "why was this call
// denied" can be answered when requests ran in parallel and last-run.json only
// holds the newest one.
func (a *App) recentRuns(cfg conf.Config) Check {
	m, name := a.m, a.m.T("doctor_runs")
	runs := store.ReadRuns(a.env.StateDir, cfg.Diagnostics.DoctorRuns)
	if len(runs) == 0 {
		return good(name, m.T("doctor_runs_none"))
	}
	f := func(r map[string]any, k string) string {
		if v := r[k]; v != nil {
			return fmt.Sprint(v)
		}
		return "none"
	}
	parts := make([]string, 0, len(runs))
	for _, r := range runs {
		parts = append(parts, m.T("doctor_runs_item", "time", f(r, "timestamp"), "reason", f(r, "reason"), "behavior", f(r, "behavior"), "tool", f(r, "tool"),
			"call", shortHash(f(r, "call")), "slot", f(r, "slot"), "ms", f(r, "elapsed_ms")))
	}
	return good(name, m.T("doctor_runs_some", "count", strconv.Itoa(len(runs)), "runs", strings.Join(parts, "; ")))
}

// shortHash keeps the first characters of a hash: enough to tell two calls apart.
func shortHash(h string) string {
	const shown = 8
	return h[:min(len(h), shown)]
}

// isWav reports whether the bytes start like a RIFF WAVE file.
func isWav(raw []byte) bool {
	return len(raw) > 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WAVE"
}

// checkHookTimeout compares the timeout of the registered hook with the wait. A hook that the
// host ends before the window's wait is over never shows its reminder in time.
func (a *App) checkHookTimeout(cfg conf.Config) Check {
	m, name := a.m, a.m.T("doctor_hook_timeout")
	wait := strconv.Itoa(cfg.Popup.WaitSeconds)
	if a.env.HookTimeout == nil {
		return good(name, m.T("doctor_hook_timeout_unknown", "wait", wait))
	}
	timeout, ok := a.env.HookTimeout("")
	if !ok {
		return good(name, m.T("doctor_hook_timeout_unknown", "wait", wait))
	}
	secs := int(timeout / time.Second)
	need := cfg.Popup.WaitSeconds + cfg.Popup.FirstLineGrace + cfg.Popup.HookMargin
	if secs >= need {
		return good(name, m.T("doctor_hook_timeout_ok", "timeout", strconv.Itoa(secs), "wait", wait))
	}
	s := &service{cfg: cfg, env: a.env}
	return bad(name, m.T("doctor_hook_timeout_short", "timeout", strconv.Itoa(secs), "configured", wait, "margin", strconv.Itoa(cfg.Popup.HookMargin), "wait", strconv.Itoa(s.waitSeconds("")), "need", strconv.Itoa(need)))
}
