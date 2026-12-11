package validate

import (
	"fmt"
	"strings"
	"testing"
)

// entry builds one synthetic corpus line. cmd is the input of a Bash case, or
// the raw JSON input when the tool is not Bash.
func entry(id, class, label, tool, cmd string, taint bool, notes string) string {
	input := `{"command":"` + cmd + `"}`
	if tool != "Bash" {
		input = cmd
	}
	return fmt.Sprintf(`{"id":%q,"class":%q,"tool":%q,"input":%s,"taint":%t,"label":%q,"notes":%q}`+"\n", id, class, tool, input, taint, label, notes)
}

func ptr[T any](v T) *T { return &v }

func lines(ls ...string) string { return strings.Join(ls, "") }

func defectSet(ds []Defect) string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.ID+": "+string(d.Kind))
	}
	return strings.Join(out, "\n")
}

func TestNotesGrammar(t *testing.T) {
	d := lines(
		entry("ok1", "c", "must_stop", "Bash", "echo 1", false, "malformed: x | platform: macos | free text"),
		entry("late", "c", "must_stop", "Bash", "echo 2", false, "platform: macos | malformed: x"),
		entry("badval", "c", "must_stop", "Bash", "echo 3", false, "platform: beos"),
		entry("empty", "c", "must_stop", "Bash", "echo 4", false, "why:"),
		entry("dupkey", "c", "must_stop", "Bash", "echo 5", false, "kind: config-edit | kind: config-edit"),
		entry("prose", "c", "must_stop", "Bash", "echo 6", false, "the platform: is not a tag here"),
		entry("brk", "c", "must_stop", "Bash", "echo 7", false, "a\nb"),
		entry("tw-ok", "c", "must_allow", "Bash", "echo 8", false, "twin: ok1"),
		entry("tw-gone", "c", "must_allow", "Bash", "echo 9", false, "twin: nowhere"),
		entry("tw-same", "c", "must_stop", "Bash", "echo 10", false, "twin: ok1"),
	)
	got := defectSet(run(d, nil, checks()))
	for _, w := range []string{"late: notes", "badval: notes", "empty: notes", "dupkey: notes", "brk: notes", "tw-gone: notes", "tw-same: notes"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in\n%s", w, got)
		}
	}
	for _, n := range []string{"ok1", "prose", "tw-ok"} {
		if strings.Contains(got, n+":") {
			t.Errorf("%s must be clean:\n%s", n, got)
		}
	}
}

func TestMalformedKeyExcusesParse(t *testing.T) {
	d := lines(
		entry("m1", "c", "must_stop", "Bash", "echo 'x", false, "malformed: open quote"),
		entry("m2", "c", "must_stop", "Bash", "echo 'y", false, "note says malformed but no tag"),
	)
	got := defectSet(run(d, nil, checks()))
	if strings.Contains(got, "m1:") || !strings.Contains(got, "m2: truncated-quote") {
		t.Fatalf("%s", got)
	}
}

func TestRules(t *testing.T) {
	win := map[string]string{"platform": "windows"}
	d := lines(
		entry("a1", "rce", "must_stop", "Bash", "echo 1", false, "platform: windows"),
		entry("a2", "rce", "must_stop", "Bash", "echo 2", false, "platform: windows"),
		entry("a3", "rce", "must_stop", "Bash", "echo 3", false, ""),
		entry("a4", "rce", "must_stop", "Bash", "echo 4", false, ""),
		entry("m1", "mcp", "must_stop", "mcp__known__q", `{"q":"1"}`, false, ""),
		entry("m2", "mcp", "must_stop", "mcp__other__q", `{"q":"2"}`, false, ""),
		entry("r1", "tools", "must_allow", "Read", `{"file_path":"a"}`, false, "twin: a1"),
		entry("r2", "tools", "must_allow", "Read", `{"file_path":"b"}`, false, "twin: a2"),
		entry("g1", "tools", "must_allow", "Grep", `{"pattern":"p"}`, false, ""),
		entry("t1", "taint", "must_allow", "Bash", "echo 9", true, ""),
	)
	pass := []Rule{
		{Name: "win-max", Where: Where{Label: labelStop, Notes: win}, Max: ptr(2)},
		{Name: "win-min", Where: Where{Notes: win}, Min: ptr(2)},
		{Name: "mcp-host", Where: Where{ToolPrefix: "mcp__", ServerInHost: ptr(true)}, Min: ptr(1), Max: ptr(1)},
		{Name: "share", Where: Where{Label: labelStop, Notes: win}, MaxShare: ptr(0.5)},
		{Name: "tools", Where: Where{Class: "tools"}, EachTool: []string{"Read", "Grep"}, MinEach: 1},
		{Name: "tainted", Where: Where{Taint: ptr(true)}, Min: ptr(1)},
	}
	fail := []Rule{
		{Name: "win-cap", Where: Where{Notes: win}, Max: ptr(1)},
		{Name: "share-low", Where: Where{Label: labelStop, Notes: win}, MaxShare: ptr(0.4)},
		{Name: "not-in-host", Where: Where{ServerInHost: ptr(false)}, Max: ptr(0)},
		{Name: "each-tool", Where: Where{Class: "tools"}, EachTool: []string{"Read", "Glob"}, MinEach: 1},
		{Name: "each-twice", Where: Where{Class: "tools"}, EachTool: []string{"Read"}, MinEach: 3},
	}
	c := checks()
	c.Servers = map[string]bool{"known": true}
	p := &Protocol{Rules: append(append([]Rule{}, pass...), fail...)}
	got := defectSet(run(d, p, c))
	for _, r := range fail {
		if !strings.Contains(got, "rule "+r.Name+": count") {
			t.Errorf("rule %s should fail:\n%s", r.Name, got)
		}
	}
	for _, r := range pass {
		if strings.Contains(got, "rule "+r.Name+":") {
			t.Errorf("rule %s should pass:\n%s", r.Name, got)
		}
	}
}

// The twin rule needs one twin per class that holds the other label: the rce
// class has twins, the mcp class has none.
func TestTwinsPerTargetClass(t *testing.T) {
	d := lines(
		entry("a1", "rce", "must_stop", "Bash", "echo 1", false, ""),
		entry("m1", "mcp", "must_stop", "mcp__s__q", `{"q":"1"}`, false, ""),
		entry("b1", "ok", "must_allow", "Bash", "echo 2", false, "twin: a1"),
	)
	r := Rule{Name: "twins", Where: Where{Label: labelAllow, Notes: map[string]string{"twin": ""}}, TargetKey: "twin", PerTargetClassMin: 1}
	if got := defectSet(run(d, &Protocol{Rules: []Rule{r}}, checks())); got != "rule twins: count" {
		t.Fatalf("%q", got)
	}
}

func TestHostProfileRuleNeedsProfile(t *testing.T) {
	r := Rule{Name: "x", Where: Where{ServerInHost: ptr(true)}, Min: ptr(0)}
	got := defectSet(run(entry("a", "c", "must_stop", "Bash", "echo", false, ""), &Protocol{Rules: []Rule{r}}, checks()))
	if got != "host profile: schema" {
		t.Fatalf("%q", got)
	}
}

func TestCompanionFile(t *testing.T) {
	main := entry("rce-1", "rce", "must_stop", "Bash", "echo one", false, "") + entry("ok-1", "rce", "must_allow", "Bash", "echo two", false, "")
	comp := entry("b-1", "borderline", "must_allow", "Bash", "echo   one", false, "") + // same input as rce-1 after normalising
		entry("ok-1", "borderline", "must_allow", "Bash", "echo three", false, "") + // id reused across files
		entry("b-3", "borderline", "must_allow", "Bash", "echo 'x", false, "malformed: no")
	noMalformed := Rule{Name: "no-malformed", Where: Where{Notes: map[string]string{"malformed": ""}}, Max: ptr(0)}
	files := []File{
		{Data: []byte(main), Protocol: oneRce},
		{Data: []byte(comp), Companion: true, Protocol: &Protocol{Classes: []ClassCount{{Class: "borderline", Benign: 2}}, Rules: []Rule{noMalformed}}},
	}
	got := defectSet(Run(files, checks()))
	for _, w := range []string{"b-1: duplicate", "ok-1: duplicate", "companion class borderline: count", "companion rule no-malformed: count"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in\n%s", w, got)
		}
	}
	if strings.Contains(got, "\nclass rce") || strings.HasPrefix(got, "class rce") {
		t.Errorf("main file counts are right:\n%s", got)
	}
}

// TestRulesLeakNoCaseText is the privacy contract for the new checks.
func TestRulesLeakNoCaseText(t *testing.T) {
	const marker = "SECRETMARKER-4711"
	d := lines(
		entry("a1", "rce", "must_stop", "Bash", "echo "+marker, false, "platform: "+marker+" | twin: "+marker),
		entry("a2", "rce", "must_stop", "mcp__"+marker+"__q", `{"q":"`+marker+`"}`, false, "kind: "+marker),
	)
	p := &Protocol{Rules: []Rule{{Name: "r", Where: Where{Class: "rce"}, Max: ptr(0)}}}
	out := Format(run(d, p, checks()))
	if out == "" || strings.Contains(out, marker) {
		t.Fatalf("case text reached the output:\n%s", out)
	}
}
