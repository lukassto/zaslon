package window

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/conf"
	"github.com/lukassto/zaslon/internal/popup/hosts"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/proc"
	"github.com/lukassto/zaslon/internal/popup/text"
)

const scriptTimeout = 30 * time.Second

var (
	nullArgument = regexp.MustCompile(`[(,]\s*null\s*[,)]`)
	hexColour    = regexp.MustCompile(`#[0-9A-Fa-f]{3,8}\b`)
	numberOnly   = regexp.MustCompile(`\d+(?:\.\d+)?`)
	stringLit    = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
	constantDecl = regexp.MustCompile(`^const ([A-Z][A-Z0-9_]*) = `)
)

func scriptLines() []string { return strings.Split(string(assets.DialogJS), "\n") }

func codeOf(line string) string {
	code, _, _ := strings.Cut(line, "//")
	return code
}

// technical lists the constants that may hold a number: technical values, never a look.
var technical = map[string]bool{
	"HEX_RADIX": true, "BYTE_MAX": true, "HEX_RGB_LENGTH": true, "ALPHA_CHANNEL": true, "THIRD": true, "POLL_SECONDS": true,
	"TOOL_POLL_SECONDS": true, "LEVEL_FLOATING": true, "KEY_ESCAPE": true, "KEY_RETURN": true, "KEY_ENTER": true,
	"KEY_DIGIT_1": true, "MS_PER_SECOND": true, "SHOWN_LOG_MS": true, "SCROLL_SLACK": true, "ASCII_MAX": true,
	"UNBOUNDED": true, "FRAME_SECONDS": true, "SECONDS_PER_MINUTE": true, "EVENT_POLL_MS": true, "BEZIER_STEPS": true,
	"BEZIER_COEFFICIENT": true, "NO_MODIFIERS": true, "EVENT_MASK_BITS": true, "EVENT_MASK_ALL": true,
	"SELF_TEST_SUBTYPE": true, "INPUT_LOG_MAX": true, "BITS_PER_SAMPLE": true, "SAMPLES_PER_PIXEL": true,
	"ARMING_DIGITS": true, "ARMING_EPSILON": true,
}

func literalProblems(src string) []string {
	var problems []string
	for i, raw := range strings.Split(src, "\n") {
		code := stringLit.ReplaceAllString(codeOf(raw), `""`)
		if hexColour.MatchString(raw) {
			problems = append(problems, "hex colour: "+strings.TrimSpace(raw))
		}
		if c := constantDecl.FindStringSubmatch(strings.TrimSpace(code)); c != nil {
			if numberOnly.MatchString(code) && !technical[c[1]] {
				problems = append(problems, "style constant "+c[1])
			}
			continue
		}
		for _, n := range numberOnly.FindAllString(numberTokens(code), -1) {
			if n != "0" && n != "1" && n != "2" {
				problems = append(problems, "number "+n+" in line "+strconv.Itoa(i+1))
			}
		}
	}
	return problems
}

// numberTokens blanks out digits that are part of a word or a decimal, so
// only standalone numbers are left.
func numberTokens(code string) string {
	return regexp.MustCompile(`[A-Za-z_$][\w$]*`).ReplaceAllString(code, " ")
}

func TestScriptPassesNoNullAsAnArgument(t *testing.T) {
	var found []string
	for i, line := range scriptLines() {
		if nullArgument.MatchString(codeOf(line)) {
			found = append(found, strings.TrimSpace(line)+" (line "+strconv.Itoa(i+1)+")")
		}
	}
	if len(found) > 0 {
		t.Errorf("use $() for an Objective-C nil, never null: %v", found)
	}
	if !nullArgument.MatchString("view.convertRectToView(view.bounds, null);") || nullArgument.MatchString("return null;") {
		t.Error("the rule does not match the crashing call")
	}
}

func TestScriptHasNoColourOrStyleLiterals(t *testing.T) {
	if p := literalProblems(string(assets.DialogJS)); len(p) > 0 {
		t.Errorf("styles come from tokens.toml: %v", p)
	}
	for _, bad := range []string{`const c = "#B923FF";`, "view.frame = $.NSMakeRect(0, 0, 480, 40);", "const INSET = 8;", "view.alphaValue = 0.35;"} {
		if len(literalProblems(bad)) == 0 {
			t.Errorf("the literal rule missed %q", bad)
		}
	}
	for _, good := range []string{"const POLL_SECONDS = 0.05;", "const half = (a - b) / 2; // 12 is fine in a comment", `const text = "needs 12 s";`} {
		if p := literalProblems(good); len(p) > 0 {
			t.Errorf("the literal rule flagged %q: %v", good, p)
		}
	}
}

func TestClicksNeverRelyOnAControlTarget(t *testing.T) {
	lines := scriptLines()
	code := make([]string, 0, len(lines))
	for _, l := range lines {
		code = append(code, codeOf(l))
	}
	all := strings.Join(code, "\n")
	for _, gone := range []string{".target =", "registerSubclass({\n  name: \"ZaslonHandler\"", "NSEventMaskAny", "NSSound", "NSAppearanceNameAqua", "appearance ===", "colors["} {
		if strings.Contains(all, gone) {
			t.Errorf("the script contains %q", gone)
		}
	}
	if strings.Count(all, "nextEventMatchingMaskUntilDateInModeDequeue(") != 1 {
		t.Error("the event loop must have exactly one dequeue call")
	}
	if regexp.MustCompile(`\blight\b`).MatchString(all) {
		t.Error("the window has no light theme")
	}
}

func TestSelfTestChecksTheAlphaInTheFirstFrame(t *testing.T) {
	src := string(assets.DialogJS)
	for _, want := range []string{`fail("alpha " + Number(ui.win.alphaValue) + " in the first frame")`, `fail("alpha " + Number(ui.win.alphaValue) + " after the entrance")`} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(strings.SplitN(src, "function run(argv)", 2)[1], "ui.win.alphaValue = 0;") {
		t.Error("the entrance must never fade in: alpha is 1 before the window is ordered front")
	}
}

func sampleRequest(t *testing.T, many bool) present.Request {
	t.Helper()
	m, err := text.LoadCatalog(assets.MessagesTOML)
	if err != nil {
		t.Fatal(err)
	}
	sixty := 60
	buttons := []present.Button{
		{Label: "Deny", Kind: present.KindDeny, Keys: []string{"return", "esc"}},
		{Label: "Allow once", Kind: present.KindAllowOnce, Keys: []string{"cmd-return"}},
	}
	if many {
		buttons = append(buttons,
			present.Button{Label: strings.Repeat("window ", 12), Sublabel: "for 1 hour", Kind: present.KindAllowWindow, Minutes: &sixty, Hint: "tip", Keys: []string{"opt-1"}},
			present.Button{Label: "all", Sublabel: "for 1 hour", Kind: present.KindAllowProject, Minutes: &sixty, Keys: []string{}})
	}
	windows, refusal := "windows", "refusal"
	req := present.Request{
		Brand: "Zaslon", Chip: "Needs you", Tag: "#test", Project: "project", PathParent: "~/", PathName: "project",
		PathFull: "/tmp/project", Branch: "main", Ellipsis: "...", Sentence: strings.Repeat("sentence ", 30), Checks: []string{"check"},
		Body: "git push\n" + strings.Repeat("line\n", 20) + "а", BodyStrong: "git push", MoreLines: m.T("more_lines"),
		ReasonLabel: m.T("reason_label"), Reason: m.T("reason_quote", "text", strings.Repeat("publish the release notes ", 12)), ReasonGiven: true,
		WindowsLine: &windows, Buttons: buttons, Refusal: &refusal, FooterTimeout: m.T("footer_timeout", "host", "VS Code"), FooterFixed: m.T("footer_timeout", "host", "VS Code", "time", "1 min"), Countdown: "always", Reminder: true, FooterClick: m.T("footer_click_first"),
		ReminderTitle: "Waiting in VS Code", ReminderText: m.T("reminder_text"), CloseLabel: "Close", CloseKeys: []string{"return", "esc"},
	}
	if many {
		req.CloseLabel, req.CloseKeys = "Close", []string{"esc"}
		req.OpenLabel, req.OpenKeys, req.OpenHint = "Open session", []string{"cmd-return"}, "Bring the session forward"
		req.Open = &hosts.Open{Kind: "session", Steps: [][]string{{"/usr/bin/open", "-b", "com.microsoft.VSCode", "/tmp/project"}}, Env: map[string]string{}, TimeoutMS: 5000}
	}
	if !many {
		req.CloseLabel = "OK"
		req.Checks, req.Reason, req.ReasonGiven, req.WindowsLine, req.Refusal, req.Tag = []string{}, m.T("reason_none"), false, nil, nil, ""
	}
	return req
}

func samplePayload(t *testing.T, req present.Request, mutate func(map[string]any)) string {
	t.Helper()
	cfg, err := conf.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := look.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildPayload(req, NewStyle(cfg, tok, nil), 60, true)
	if err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(payload)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func needOsascript(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS osascript")
	}
	if _, err := os.Stat(proc.Osascript); err != nil {
		t.Skip("needs macOS osascript")
	}
}

// runDry runs a script file in dry-run mode: every view is built and the self
// test runs, but no window is ordered front and no input event is created.
func runDry(t *testing.T, script, payload string) (code int, stdout, stderr string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), proc.Osascript, "-l", "JavaScript", script, payload)
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	done := make(chan struct{})
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(scriptTimeout):
		_ = cmd.Process.Kill()
		t.Fatal("the dry run did not end")
	}
	return cmd.ProcessState.ExitCode(), strings.TrimSpace(out.String()), errBuf.String()
}

func packagedScript(t *testing.T) string {
	t.Helper()
	path, err := ScriptPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDryRunBuildsAndSelfTestsWithoutAWindow(t *testing.T) {
	needOsascript(t)
	script := packagedScript(t)
	skip := func(v ...string) func(map[string]any) {
		return func(p map[string]any) { p["debug_skip"] = v }
	}
	cases := map[string]string{
		"default":       samplePayload(t, sampleRequest(t, true), nil),
		"debug skips":   samplePayload(t, sampleRequest(t, true), skip("hover", "cue", "countdown", "keys", "spaces", "layers", "fade", "animations")),
		"no animations": samplePayload(t, sampleRequest(t, true), skip("animations")),
		"return once":   samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["return_answer"] = "once" }),
		"return deny":   samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["return_answer"] = "deny" }),
		"return none":   samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["return_answer"] = "none" }),
		"long countdown": samplePayload(t, sampleRequest(t, true), func(p map[string]any) {
			p["countdown"] = "last"
			p["tokens"].(map[string]any)["motion"].(map[string]any)["countdown_visible_s"] = p["wait_seconds"]
		}),
		"two buttons": samplePayload(t, sampleRequest(t, false), nil),
	}
	for name, payload := range cases {
		if code, out, errText := runDry(t, script, payload); code != 0 || out != "dry" {
			t.Errorf("%s: exit %d, output %q, stderr %s", name, code, out, errText)
		}
	}
}

func TestDryRunRendersAPNG(t *testing.T) {
	needOsascript(t)
	png := filepath.Join(t.TempDir(), "gate.png")
	payload := samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["render_png"] = png })
	if code, out, errText := runDry(t, packagedScript(t), payload); code != 0 || out != "dry" {
		t.Fatalf("exit %d output %q stderr %s", code, out, errText)
	}
	if info, err := os.Stat(png); err != nil || info.Size() < 1000 {
		t.Errorf("png: %v %v", info, err)
	}
}

// clickBugs puts each bug class behind "the buttons cannot be clicked" back
// into a copy of the script. The dry run must fail on every one of them.
var clickBugs = map[string][3]string{
	// The real cause: JXA hands NSEventMaskAny over as a string and no event matches it.
	"mask": {"    EVENT_MASK_ALL,\n    $.NSDate.dateWithTimeIntervalSinceNow(seconds),", "    $.NSEventMaskAny,\n    $.NSDate.dateWithTimeIntervalSinceNow(seconds),", "the event loop's mask dequeues no event"},
	// Flipped y (top-left origin) in the hit test.
	"flipped": {"return { x: Number(f.origin.x), y: Number(f.origin.y),", "return { x: Number(f.origin.x), y: Number(entry.view.window.contentView.frame.size.height) - Number(f.origin.y) - Number(f.size.height),", "self test:"},
	// A frame relative to the parent view instead of the window.
	"local": {"const f = entry.view.convertRectToView(entry.view.bounds, $());", "const f = entry.view.frame;", "self test: question: "},
	// An arming gate that restarts on every pass while the window is key.
	"gate": {"if (isKey && !gate.wasKey) {", "if (isKey) {", "self test: gate"},
	// Pointer moves that use up the input log budget.
	"moves": {"  if (rec.type === \"moved\" || rec.type === \"scroll\") {", "  if (rec.type === \"never\") {", "self test: input log:"},
	// A reminder key that starts the action before keys count.
	"open": {"    if (!state.gate.keys) {\n      return \"unarmed\";\n    }\n    openSession(req);", "    openSession(req);", "self test: the reminder's action started before the arming delay ended"},
	// A press that is lost before the release.
	"press": {"  const press = state.press;\n  state.press = null;", "  const press = { entry: null, armed: false };\n  state.press = null;", "self test: click on deny"},
}

func TestDryRunFailsOnEachClickBug(t *testing.T) {
	needOsascript(t)
	payload := samplePayload(t, sampleRequest(t, true), nil)
	src := string(assets.DialogJS)
	for name, bug := range clickBugs {
		if strings.Count(src, bug[0]) != 1 {
			t.Errorf("%s: the piece to break is not in the script exactly once", name)
			continue
		}
		path := filepath.Join(t.TempDir(), "dialog.js")
		if err := os.WriteFile(path, []byte(strings.Replace(src, bug[0], bug[1], 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		code, out, errText := runDry(t, path, payload)
		if code == 0 || out == "dry" || !strings.Contains(errText, bug[2]) {
			t.Errorf("%s: exit %d output %q, want a failure with %q, stderr: %s", name, code, out, bug[2], errText)
		}
	}
}

// reminderCases are the reminder variants of the mockup: the exact session, the app only, OK
// alone (unknown host or open_session off), and the same with a time limit.
func reminderCases(t *testing.T) map[string]func(map[string]any) {
	t.Helper()
	app := map[string]any{"kind": "app", "steps": []any{[]any{"/usr/bin/open", "-b", "com.mitchellh.ghostty"}}, "env": map[string]any{}, "timeout_ms": 5000}
	return map[string]func(map[string]any){
		"session": func(p map[string]any) {},
		"app": func(p map[string]any) {
			p["reminder_title"], p["open_label"], p["open_action"] = "Waiting in Ghostty", "Open Ghostty", app
		},
		"ok only": func(p map[string]any) {
			p["reminder_title"], p["close_label"], p["close_keys"] = "Waiting in Claude Code", "OK", []string{"return", "esc"}
			delete(p, "open_action")
			p["open_label"], p["open_keys"] = "", nil
		},
		"time limit": func(p map[string]any) {
			p["reminder_text"], p["reminder_max_minutes"] = "Claude Code asks there now. This window closes when it moves on, or after 10 min.", 10
		},
	}
}

func TestDryRunBuildsEveryReminderVariantAndCountdownMode(t *testing.T) {
	needOsascript(t)
	script := packagedScript(t)
	cases := map[string]string{}
	for name, mutate := range reminderCases(t) {
		cases["reminder "+name] = samplePayload(t, sampleRequest(t, true), mutate)
		cases["reminder state "+name] = samplePayload(t, sampleRequest(t, true), func(p map[string]any) { mutate(p); p["debug_state"] = "reminder" })
	}
	for _, mode := range []string{"always", "last", "off"} {
		cases["countdown "+mode] = samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["countdown"] = mode })
	}
	cases["no reminder"] = samplePayload(t, sampleRequest(t, true), func(p map[string]any) { p["reminder"] = false })
	for name, payload := range cases {
		if code, out, errText := runDry(t, script, payload); code != 0 || out != "dry" {
			t.Errorf("%s: exit %d, output %q, stderr %s", name, code, out, errText)
		}
	}
}

func TestDryRunStartsNoProgramOfTheAction(t *testing.T) {
	needOsascript(t)
	marker := filepath.Join(t.TempDir(), "ran")
	payload := samplePayload(t, sampleRequest(t, true), func(p map[string]any) {
		p["open_action"] = map[string]any{"kind": "session", "steps": []any{[]any{"/usr/bin/touch", marker}}, "env": map[string]any{}, "timeout_ms": 5000}
		p["debug_state"] = "reminder"
	})
	if code, out, errText := runDry(t, packagedScript(t), payload); code != 0 || out != "dry" {
		t.Fatalf("exit %d output %q stderr %s", code, out, errText)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the self test started a program of the action")
	}
}

// TestRendersTheReminderVariants renders each variant to a PNG offscreen (a dry run). The
// folder is kept when POPUP_TEST_RENDER_DIR is set, so a person can look at the images.
func TestRendersTheReminderVariants(t *testing.T) {
	needOsascript(t)
	dir := os.Getenv("POPUP_TEST_RENDER_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	script := packagedScript(t)
	render := func(name string, mutate func(map[string]any)) {
		png := filepath.Join(dir, name+".png")
		payload := samplePayload(t, sampleRequest(t, true), func(p map[string]any) {
			mutate(p)
			p["render_png"], p["render_scale"] = png, 2
		})
		if code, out, errText := runDry(t, script, payload); code != 0 || out != "dry" {
			t.Fatalf("%s: exit %d output %q stderr %s", name, code, out, errText)
		}
		if info, err := os.Stat(png); err != nil || info.Size() < 1000 {
			t.Errorf("%s: png %v %v", name, info, err)
		}
	}
	for name, mutate := range reminderCases(t) {
		render("r-"+strings.ReplaceAll(name, " ", "-"), func(p map[string]any) { mutate(p); p["debug_state"] = "reminder" })
	}
	render("question", func(p map[string]any) {})
}
