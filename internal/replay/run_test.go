package replay

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

var testNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func fixture(t *testing.T, path string) *fstest.MapFile {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return &fstest.MapFile{Data: b, ModTime: testNow}
}

func baseOptions(t *testing.T, files fstest.MapFS, events *[]string) Options {
	t.Helper()
	cfg := testConfig(t)
	path := ""
	if _, ok := files["c/s.jsonl"]; ok {
		path = "c"
	}
	return Options{
		Path:   path,
		Config: cfg, FS: mapFS{files}, Formats: []Format{CodexFormat(cfg), ClaudeFormat(cfg)},
		Agent: "auto", Home: "home",
		Primary: fakeEval{events: events, rules: map[string]Decision{
			".aws": {VerdictDeny, "secrets.cloud"},
			".env": {VerdictAsk, "secrets.env"},
			"git":  {VerdictAsk, "git.any"},
		}},
		Redact: func(s string) string { return strings.ReplaceAll(s, "SECRET", "[REDACTED]") },
	}
}

func twoAgents(t *testing.T) fstest.MapFS {
	t.Helper()
	return fstest.MapFS{
		"home/.claude/projects/p/s.jsonl":                                       fixture(t, "testdata/claude/session.jsonl"),
		"home/.codex/sessions/2026/11/30/rollout-2026-11-30T10-00-00-cx1.jsonl": fixture(t, "testdata/codex/rollout-2026-11-30T10-00-00-cx1.jsonl"),
	}
}

func TestRunBothAgentsDefaultRoots(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	rep, err := Run(context.Background(), baseOptions(t, twoAgents(t), &ev))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Files != 2 || rep.Sessions != 2 || rep.Calls != 10 {
		t.Fatalf("files %d sessions %d calls %d", rep.Files, rep.Sessions, rep.Calls)
	}
	// claude: deny .aws; ask .env. codex: deny .aws; ask git status.
	if rep.Verdicts.Deny != 2 || rep.Verdicts.Ask != 2 || rep.Verdicts.Allow != 6 {
		t.Fatalf("verdicts %+v", rep.Verdicts)
	}
	if rep.SkippedLines != 0 {
		t.Errorf("a line that is not JSON is skipped quietly, not counted as oversize: %d", rep.SkippedLines)
	}
	if rep.Rules[0].Rule != "secrets.cloud" || rep.Rules[0].Count != 2 {
		t.Errorf("rules %+v", rep.Rules)
	}
	if rep.AskPer100 != 20 || rep.AskPerSession != 1 {
		t.Errorf("rates %v %v", rep.AskPer100, rep.AskPerSession)
	}
}

func TestRunTaintOrderPostBeforeNextPre(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	_, err := Run(context.Background(), baseOptions(t, fstest.MapFS{"c/s.jsonl": fixture(t, "testdata/claude/session.jsonl")}, &ev))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(ev, ",")
	want := "pre:Bash,post:Bash,pre:Bash,pre:Read,pre:Bash,pre:WebFetch,post:WebFetch"
	if got != want {
		t.Fatalf("order\n got %s\nwant %s", got, want)
	}
}

func TestRunShapesAreRedactedAndGeneralised(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	line := `{"sessionId":"s","cwd":"/Users/dev/proj","message":{"content":[` +
		`{"type":"tool_use","id":"a","name":"Bash","input":{"command":"git push SECRET /Users/dev/proj/x /home/bob/y"}},` +
		`{"type":"tool_use","id":"b","name":"Bash","input":{"command":"git   push\n\tSECRET /Users/dev/proj/x /home/bob/y"}}]}}` + "\n"
	files := fstest.MapFS{"c/s.jsonl": {Data: []byte(line)}}
	rep, err := Run(context.Background(), baseOptions(t, files, &ev))
	if err != nil {
		t.Fatal(err)
	}
	want := "Bash: git push [REDACTED] $PROJECT/x ~/y"
	if len(rep.TopAsked) != 1 || rep.TopAsked[0].Shape != want || rep.TopAsked[0].Count != 2 {
		t.Fatalf("top asked %+v", rep.TopAsked)
	}
	blob := rep.TopAsked[0].Shape
	for _, bad := range []string{"SECRET", "/Users/dev", "/home/bob"} {
		if strings.Contains(blob, bad) {
			t.Errorf("shape leaks %q", bad)
		}
	}
}

func TestRunFilters(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	files := twoAgents(t)
	tests := []struct {
		name  string
		edit  func(*Options)
		calls int
	}{
		{"agent claude", func(o *Options) { o.Agent = "claude"; o.Path = "home/.claude/projects" }, 5},
		{"project elsewhere", func(o *Options) { o.Project = "/Users/other" }, 0},
		{"project prefix is not a substring match", func(o *Options) { o.Project = "/Users/dev/pro" }, 0},
		{"project match", func(o *Options) { o.Project = "/Users/dev/proj" }, 10},
		{"since drops earlier calls", func(o *Options) { o.Since = time.Date(2026, 11, 30, 10, 3, 30, 0, time.UTC) }, 2},
		{"single file", func(o *Options) { o.Path = "home/.claude/projects/p/s.jsonl" }, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ev []string
			o := baseOptions(t, files, &ev)
			tt.edit(&o)
			rep, err := Run(context.Background(), o)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Calls != tt.calls {
				t.Fatalf("calls %d, want %d", rep.Calls, tt.calls)
			}
		})
	}
}

func TestRunSinceStillJudgesEarlierCallsForTaint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	o := baseOptions(t, fstest.MapFS{"c/s.jsonl": fixture(t, "testdata/claude/session.jsonl")}, &ev)
	o.Since = time.Date(2026, 11, 30, 10, 4, 0, 0, time.UTC)
	rep, _ := Run(context.Background(), o)
	if rep.Calls != 1 || len(ev) != 7 {
		t.Fatalf("calls %d, events %v", rep.Calls, ev)
	}
}

func TestRunCompare(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var a, b []string
	o := baseOptions(t, fstest.MapFS{"c/s.jsonl": fixture(t, "testdata/claude/session.jsonl")}, &a)
	o.Compare = fakeEval{events: &b, rules: map[string]Decision{".aws": {VerdictAsk, "secrets.cloud"}}}
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	k := rep.Compare
	if k == nil || k.Changed != 2 || k.Verdicts.Ask != 1 || len(k.Transitions) != 2 {
		t.Fatalf("compare %+v", k)
	}
	if len(k.Examples) != 2 {
		t.Fatalf("examples %+v", k.Examples)
	}
}

func TestRunLimits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		sb.WriteString(`{"cwd":"/w","message":{"content":[{"type":"tool_use","id":"` + string(rune('a'+i%26)) + `","name":"Bash","input":{"command":"git ` + strings.Repeat("x", i) + `"}}]}}` + "\n")
	}
	sb.WriteString(strings.Repeat("z", 5000) + "\n") // longer than the line limit below
	o := baseOptions(t, fstest.MapFS{"c/s.jsonl": {Data: []byte(sb.String())}}, &ev)
	o.Config.Limits.MaxShapes = 10
	o.Config.Limits.MaxLineBytes = 1000
	rep, err := Run(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Calls != 50 || rep.ShapesDropped != 40 || len(rep.TopAsked) != 10 || rep.SkippedLines != 1 {
		t.Fatalf("calls %d dropped %d top %d skipped %d", rep.Calls, rep.ShapesDropped, len(rep.TopAsked), rep.SkippedLines)
	}
}

func TestRunErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	var ev []string
	o := baseOptions(t, fstest.MapFS{}, &ev)
	if _, err := Run(context.Background(), o); !errors.Is(err, ErrNoFiles) {
		t.Errorf("empty home: %v", err)
	}
	o.Path = "missing"
	if _, err := Run(context.Background(), o); err == nil {
		t.Error("a missing explicit path must fail")
	}
	o.Redact = nil
	if _, err := Run(context.Background(), o); err == nil {
		t.Error("missing redactor must fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	o = baseOptions(t, twoAgents(t), &ev)
	if _, err := Run(ctx, o); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestDiscoverSkipsOldFilesAndOtherSuffixes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixtures use POSIX paths (/p, /opt, /work), which are not absolute on Windows")
	}
	old := fixture(t, "testdata/claude/session.jsonl")
	old.ModTime = testNow.AddDate(0, 0, -30)
	files := fstest.MapFS{
		"home/.claude/projects/a/old.jsonl": old,
		"home/.claude/projects/a/new.jsonl": fixture(t, "testdata/claude/session.jsonl"),
		"home/.claude/projects/a/notes.txt": {Data: []byte("x")},
	}
	var ev []string
	o := baseOptions(t, files, &ev)
	o.Since = testNow.AddDate(0, 0, -1)
	srcs, err := discover(o)
	if err != nil || len(srcs) != 1 || !strings.HasSuffix(srcs[0].path, "new.jsonl") {
		t.Fatalf("%v %v", srcs, err)
	}
}

func TestScanLines(t *testing.T) {
	in := "a\n" + strings.Repeat("b", 200000) + "\nlast"
	var got []string
	skipped, err := scanLines(bytes.NewReader([]byte(in)), 100000, func(l []byte) bool {
		got = append(got, strings.TrimSpace(string(l)))
		return true
	})
	if err != nil || skipped != 1 || len(got) != 2 || got[0] != "a" || got[1] != "last" {
		t.Fatalf("got %v skipped %d err %v", got, skipped, err)
	}
	n := 0
	_, _ = scanLines(strings.NewReader("1\n2\n3\n"), 10, func([]byte) bool { n++; return false })
	if n != 1 {
		t.Errorf("fn returning false must stop, got %d calls", n)
	}
}

func TestParseSince(t *testing.T) {
	tests := []struct {
		in   string
		want time.Time
		bad  bool
	}{
		{"", time.Time{}, false},
		{"36h", testNow.Add(-36 * time.Hour), false},
		{"7d", testNow.AddDate(0, 0, -7), false},
		{"2026-11-01", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), false},
		{"yesterday", time.Time{}, true},
		{"-5h", time.Time{}, true},
	}
	for _, tt := range tests {
		got, err := ParseSince(tt.in, testNow)
		if (err != nil) != tt.bad || !got.Equal(tt.want) {
			t.Errorf("ParseSince(%q) = %v, %v", tt.in, got, err)
		}
	}
}

func TestDefaultConfig(t *testing.T) {
	c, err := DefaultConfig()
	if err != nil || len(c.homeRE) == 0 {
		t.Fatalf("%v %+v", err, c)
	}
}

func TestWithin(t *testing.T) {
	for dir, want := range map[string]bool{"/a/b": true, "/a/b/c": true, "/a/bc": false, "/a": false, "": false} {
		if got := within(dir, "/a/b"); got != want {
			t.Errorf("within(%q) = %v", dir, got)
		}
	}
}
