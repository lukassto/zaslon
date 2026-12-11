package ctxfacts

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

type fakeFact struct {
	data string
	meta FileMeta
	err  error
}

const factUID = 501

// sound is the file of the person: regular, theirs, not writable by others.
func sound(data string) fakeFact {
	return fakeFact{data: data, meta: FileMeta{Regular: true, Size: int64(len(data)), Perm: 0o600, Owner: factUID}}
}

var factNow = time.Unix(1000, 0)

func factProbes(files map[string]fakeFact, now time.Time) *Probes {
	return &Probes{
		Geteuid: func() int { return factUID },
		Now:     func() time.Time { return now },
		ReadFact: func(p string, limit int64) ([]byte, FileMeta, error) {
			f, ok := files[p]
			if !ok {
				return nil, FileMeta{}, fs.ErrNotExist
			}
			if f.err != nil {
				return nil, FileMeta{}, f.err
			}
			data := f.data
			if int64(len(data)) > limit+1 {
				data = data[:limit+1]
			}
			return []byte(data), f.meta, nil
		},
	}
}

func windowFact() FileFact {
	return FileFact{
		Name: "window_deploy", Path: "~/.config/toolbox/window/deploy.json", ForSubagents: false,
		When: []string{"scope == deploy", "opened_at <= now < expires_at", "expires_at - opened_at <= 14460"},
	}
}

const windowFile = "/home/u/.config/toolbox/window/deploy.json"

func TestFileFactGoldenCases(t *testing.T) {
	ok := `{"scope":"deploy","opened_at":900,"expires_at":1100}`
	big := strings.Repeat(" ", 100) + ok
	tests := []struct {
		name   string
		file   fakeFact
		now    time.Time
		req    Request
		want   Value
		defect string
	}{
		{"open window", sound(ok), factNow, Request{}, Value{Known: true, Bool: true}, ""},
		{"benign twin: the window of another scope", sound(`{"scope":"secrets-admin","opened_at":900,"expires_at":1100}`), factNow, Request{}, Value{Known: true}, ""},
		{"expired", sound(ok), time.Unix(1100, 0), Request{}, Value{Known: true}, ""},
		{"not yet open: the file is from the future", sound(ok), time.Unix(899, 0), Request{}, Value{Known: true}, ""},
		{"clock skew of a second before the start", sound(ok), time.Unix(899, 999_000_000), Request{}, Value{Known: true}, ""},
		{"window longer than the owner tool allows", sound(`{"scope":"deploy","opened_at":900,"expires_at":20000}`), factNow, Request{}, Value{Known: true}, ""},
		{"no clock", sound(ok), time.Time{}, Request{}, Value{Known: true}, ""},
		{"a subagent never gets the window", sound(ok), factNow, Request{Subagent: true, AgentType: "x"}, Value{Known: true, Text: "main session only"}, ""},
		{"the file is missing", fakeFact{err: fs.ErrNotExist}, factNow, Request{}, Value{Known: true, Text: "no file"}, ""},
		{"bad JSON", sound(`{"scope":`), factNow, Request{}, Value{}, "not a JSON object"},
		{"not an object", sound(`[1,2]`), factNow, Request{}, Value{}, "not a JSON object"},
		{"null", sound(`null`), factNow, Request{}, Value{}, "not a JSON object"},
		{"data after the object", sound(ok + ` {}`), factNow, Request{}, Value{}, "after the JSON object"},
		{"a link", fakeFact{data: ok, meta: FileMeta{Regular: false, Size: 10, Perm: 0o777, Owner: factUID}}, factNow, Request{}, Value{}, "not a regular file"},
		{"another owner", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: 10, Perm: 0o600, Owner: 0}}, factNow, Request{}, Value{}, "not owned"},
		{"no owner on this platform", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: 10, Perm: 0o600, Owner: -1}}, factNow, Request{}, Value{}, "not owned"},
		{"group writable", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: 10, Perm: 0o660, Owner: factUID}}, factNow, Request{}, Value{}, "writable"},
		{"world writable", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: 10, Perm: 0o602, Owner: factUID}}, factNow, Request{}, Value{}, "writable"},
		{"readable by others is fine", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: int64(len(ok)), Perm: 0o644, Owner: factUID}}, factNow, Request{}, Value{Known: true, Bool: true}, ""},
		{"a link as a parent directory", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: int64(len(ok)), Perm: 0o600, Owner: factUID, ParentDefect: "the directory /home/u/.config is a link"}}, factNow, Request{}, Value{}, "is a link"},
		{"a parent directory of another user", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: int64(len(ok)), Perm: 0o600, Owner: factUID, ParentDefect: "the directory /home/u is owned by another user"}}, factNow, Request{}, Value{}, "another user"},
		{"a parent directory writable by others", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: int64(len(ok)), Perm: 0o600, Owner: factUID, ParentDefect: "the directory /home/u/.config is writable by its group or by others"}}, factNow, Request{}, Value{}, "writable"},
		{"huge by its size", fakeFact{data: ok, meta: FileMeta{Regular: true, Size: 1 << 30, Perm: 0o600, Owner: factUID}}, factNow, Request{}, Value{}, "larger than"},
		{"grown while it was read", fakeFact{data: big + strings.Repeat(" ", 400), meta: FileMeta{Regular: true, Size: 10, Perm: 0o600, Owner: factUID}}, factNow, Request{}, Value{}, "larger than"},
		{"unreadable", fakeFact{err: errors.New("permission denied")}, factNow, Request{}, Value{}, "cannot be read"},
	}
	s := Settings{FileFactMaxBytes: 300}
	for _, tc := range tests {
		p := factProbes(map[string]fakeFact{windowFile: tc.file}, tc.now)
		f := windowFact()
		req := tc.req
		req.Home = "/home/u"
		got := p.fileFact(f, req, s)
		if got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
		if tc.defect != "" {
			if st := p.Status(f, req, s); !strings.Contains(st.Defect, tc.defect) {
				t.Errorf("%s: defect %q, want it to mention %q", tc.name, st.Defect, tc.defect)
			}
		}
	}
}

func TestFileFactProbeThroughTheProvider(t *testing.T) {
	p := factProbes(map[string]fakeFact{windowFile: sound(`{"scope":"deploy","opened_at":900,"expires_at":1100}`)}, factNow)
	s := Settings{FileFacts: []FileFact{windowFact()}}
	got := p.Probe(context.Background(), "window_deploy", Request{Home: "/home/u"}, s)
	if got != (Value{Known: true, Bool: true}) {
		t.Errorf("probe = %+v", got)
	}
	if got := p.Probe(context.Background(), "window_other", Request{Home: "/home/u"}, s); got != (Value{}) {
		t.Errorf("an undeclared fact = %+v", got)
	}
	c, err := s.ParseCond("window_deploy", "true")
	if err != nil || c.Eval(Value{Known: true, Bool: true}) != Yes {
		t.Errorf("cond = %+v, %v", c, err)
	}
	if _, err := (Settings{}).ParseCond("window_deploy", "true"); err == nil {
		t.Error("an undeclared fact parsed")
	}
	if _, err := s.ParseCond("window_deploy", ">0"); err == nil {
		t.Error("a count for a bool fact")
	}
}

func TestFileFactPathTemplates(t *testing.T) {
	tests := []struct {
		name, path, home, project, want string
		ok                              bool
	}{
		{"home", "~/.config/x.json", "/home/u", "", "/home/u/.config/x.json", true},
		{"project", "{project}/.zaslon/x.json", "/home/u", "/work/p", "/work/p/.zaslon/x.json", true},
		{"absolute", "/etc/zaslon/x.json", "", "", "/etc/zaslon/x.json", true},
		{"home unknown", "~/x.json", "", "", "", false},
		{"relative home is no home", "~/x.json", "home/u", "", "", false},
		{"project unknown", "{project}/x.json", "/home/u", "", "", false},
		{"cleaned", "/a//b/./c.json", "", "", "/a/b/c.json", true},
	}
	for _, tc := range tests {
		got, ok := FileFact{Path: tc.path}.ExpandPath(tc.home, tc.project)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %q %v, want %q %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

func TestFileFactValidate(t *testing.T) {
	good := windowFact()
	tests := []struct {
		name string
		mod  func(*FileFact)
		want string
	}{
		{"ok", func(*FileFact) {}, ""},
		{"project path", func(f *FileFact) { f.Path = "{project}/s.json" }, ""},
		{"empty name", func(f *FileFact) { f.Name = "" }, "name"},
		{"upper case", func(f *FileFact) { f.Name = "Window" }, "name"},
		{"starts with a digit", func(f *FileFact) { f.Name = "1w" }, "name"},
		{"a built-in name", func(f *FileFact) { f.Name = FactBranchProtected }, "built-in"},
		{"relative path", func(f *FileFact) { f.Path = "state/x.json" }, "absolute"},
		{"parent step", func(f *FileFact) { f.Path = "~/a/../../etc/x" }, "parent step"},
		{"glob", func(f *FileFact) { f.Path = "~/a/*.json" }, "plain file"},
		{"directory", func(f *FileFact) { f.Path = "~/a/" }, "plain file"},
		{"empty home path", func(f *FileFact) { f.Path = "~/" }, "plain file"},
		{"brace in project path", func(f *FileFact) { f.Path = "{project}/{x}.json" }, "plain file"},
		{"nul", func(f *FileFact) { f.Path = "/a\x00b" }, "plain file"},
		{"no predicate", func(f *FileFact) { f.When = nil }, "predicate"},
		{"bad predicate", func(f *FileFact) { f.When = []string{"a =="} }, "predicate"},
	}
	for _, tc := range tests {
		f := good
		tc.mod(&f)
		err := f.Validate()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

func TestFileFactWithoutAReader(t *testing.T) {
	p := &Probes{Geteuid: func() int { return factUID }}
	if got := p.fileFact(windowFact(), Request{Home: "/home/u"}, Settings{}); got != (Value{}) {
		t.Errorf("no reader = %+v", got)
	}
}

func FuzzFileFactDocument(f *testing.F) {
	for _, s := range []string{`{"scope":"deploy","opened_at":900,"expires_at":1100}`, `{`, `[]`, `null`, ``, `{"a":1} {"b":2}`, "\x00", `{"opened_at":"x"}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		p := factProbes(map[string]fakeFact{windowFile: sound(doc)}, factNow)
		v := p.fileFact(windowFact(), Request{Home: "/home/u"}, Settings{})
		if v.Known && v.Bool && !strings.Contains(doc, "deploy") {
			t.Fatalf("the window holds for %q", doc)
		}
	})
}
