package replay

import (
	"context"
	"io"
	"io/fs"
	"strings"
	"testing/fstest"
)

// mapFS adapts an in-memory tree to the FS interface.
type mapFS struct{ fstest.MapFS }

func (m mapFS) Open(name string) (io.ReadCloser, error) {
	f, err := m.MapFS.Open(name)
	if err != nil {
		return nil, err
	}
	return f, nil
}

func (m mapFS) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(m.MapFS, name) }
func (m mapFS) Stat(name string) (fs.FileInfo, error)      { return fs.Stat(m.MapFS, name) }

// fakeEval decides by substring of the primary text of a call and records the
// order of Pre and Post calls, which is how the taint order is checked.
type fakeEval struct {
	rules  map[string]Decision
	events *[]string
}

func (f fakeEval) Begin() Session { return fakeSession(f) }

type fakeSession fakeEval

func (s fakeSession) Pre(_ context.Context, c Call) Decision {
	text := primary(c.Input, []string{"command", "file_path", "url"})
	*s.events = append(*s.events, "pre:"+c.Tool)
	for sub, d := range s.rules {
		if strings.Contains(text, sub) {
			return d
		}
	}
	return Decision{Verdict: VerdictAllow}
}

func (s fakeSession) Post(_ context.Context, c Call, _ string) {
	*s.events = append(*s.events, "post:"+c.Tool)
}

func testConfig(t interface{ Fatal(...any) }) Config {
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return c
}
