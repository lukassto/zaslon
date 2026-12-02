package blast

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestDirty(t *testing.T) {
	out := " M a.go\x00M  b.go\x00?? c.txt\x00?? d.txt\x00?? e.txt\x00!! ignored\x00"
	m := Measurer{Git: &fakeGit{out: out}, Limits: testLimits()}
	got, err := m.Dirty(context.Background(), "/w")
	if err != nil || got != (DirtyResult{Modified: 2, Untracked: 3}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestDirtyCaps(t *testing.T) {
	big := strings.Repeat("?? f\x00", 300)
	m := Measurer{Git: &fakeGit{out: big}, Limits: testLimits()}
	got, _ := m.Dirty(context.Background(), "/w")
	if !got.AtLeast || got.Untracked != 100 {
		t.Errorf("entry cap: got %+v", got)
	}
	m = Measurer{Git: &fakeGit{out: "?? a\x00", truncated: true}, Limits: testLimits()}
	if got, _ := m.Dirty(context.Background(), "/w"); !got.AtLeast {
		t.Errorf("truncated output must say at least, got %+v", got)
	}
}

func TestDirtyUsesSafeFlags(t *testing.T) {
	g := &fakeGit{}
	m := Measurer{Git: g, Limits: testLimits()}
	if _, err := m.Dirty(context.Background(), "/w"); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(g.calls[0], " ")
	for _, want := range []string{"core.fsmonitor=false", "--no-optional-locks", "status"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q lack %q", joined, want)
		}
	}
}

func TestDirtyFailure(t *testing.T) {
	m := Measurer{Git: &fakeGit{err: errors.New("not a git repository")}, Limits: testLimits()}
	if _, err := m.Dirty(context.Background(), "/w"); err == nil {
		t.Fatal("a failing git must be an error")
	}
}

func TestRewrite(t *testing.T) {
	tests := []struct {
		name, out string
		want      RewriteResult
	}{
		{"four commits", "4\n", RewriteResult{Commits: 4}},
		{"at the cap", "50\n", RewriteResult{Commits: 50, AtLeast: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := &fakeGit{out: tt.out}
			m := Measurer{Git: g, Limits: testLimits()}
			got, err := m.Rewrite(context.Background(), "/w", "HEAD", "origin", "main")
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v", got, err)
			}
			if !strings.Contains(strings.Join(g.calls[0], " "), "HEAD..refs/remotes/origin/main") {
				t.Errorf("range missing in %v", g.calls[0])
			}
		})
	}
}

func TestRewriteRejectsUnsafeNames(t *testing.T) {
	for _, bad := range []string{"--upload-pack=x", "a b", "a..b", "", "-x", "a;b"} {
		g := &fakeGit{out: "1"}
		m := Measurer{Git: g, Limits: testLimits()}
		if _, err := m.Rewrite(context.Background(), "/w", "HEAD", "origin", bad); !errors.Is(err, ErrBadRef) {
			t.Errorf("branch %q: error = %v, want ErrBadRef", bad, err)
		}
		if len(g.calls) != 0 {
			t.Errorf("branch %q reached git", bad)
		}
	}
}

func TestRewriteBadOutput(t *testing.T) {
	m := Measurer{Git: &fakeGit{out: "garbage"}, Limits: testLimits()}
	if _, err := m.Rewrite(context.Background(), "/w", "HEAD", "origin", "main"); err == nil {
		t.Fatal("unparsable output must be an error")
	}
}

func TestOverwrite(t *testing.T) {
	now := fixedNow()
	f := newFakeFS(map[string]*fstest.MapFile{
		"h/.ssh/config": {Data: make([]byte, 1200), ModTime: now.Add(-72 * time.Hour)},
	})
	m := Measurer{FS: f, Now: fixedNow}
	got, err := m.Overwrite("/h/.ssh/config")
	if err != nil || got != (OverwriteResult{Exists: true, Size: 1200, Age: 72 * time.Hour}) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err := m.Overwrite("/h/.ssh/none"); err != nil || got.Exists {
		t.Fatalf("missing file: got %+v, %v", got, err)
	}
	f.errs["/h/x"] = errDenied
	if _, err := m.Overwrite("/h/x"); !errors.Is(err, errDenied) {
		t.Fatalf("error = %v", err)
	}
}
