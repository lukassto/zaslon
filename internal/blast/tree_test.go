package blast

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"
)

func sampleTree() map[string]*fstest.MapFile {
	return map[string]*fstest.MapFile{
		"w/build/a.o":          {Data: make([]byte, 100)},
		"w/build/sub/b.o":      {Data: make([]byte, 200)},
		"w/build/sub/deeper/c": {Data: make([]byte, 5)},
		"w/build/link":         {Mode: fs.ModeSymlink, Data: []byte("../..")},
		"w/build/dev":          {Mode: fs.ModeDevice},
		"w/build/pipe":         {Mode: fs.ModeNamedPipe},
		"w/one.txt":            {Data: make([]byte, 7)},
	}
}

func TestTree(t *testing.T) {
	tests := []struct {
		name      string
		targets   []string
		recursive bool
		want      TreeResult
		wantErr   error
	}{
		{"directory tree skips devices and counts a link once", []string{"/w/build"}, true, TreeResult{Files: 4, Bytes: 100 + 200 + 5 + 5}, nil},
		{"two targets add up", []string{"/w/build/sub", "/w/one.txt"}, true, TreeResult{Files: 3, Bytes: 212}, nil},
		{"single file needs no recursion", []string{"/w/one.txt"}, false, TreeResult{Files: 1, Bytes: 7}, nil},
		{"directory without a recursive flag", []string{"/w/build"}, false, TreeResult{}, ErrNotApplicable},
		{"missing target", []string{"/w/none"}, true, TreeResult{}, fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Measurer{FS: newFakeFS(sampleTree()), Limits: testLimits(), Now: fixedNow}
			got, err := m.Tree(context.Background(), tt.targets, tt.recursive)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestTreeCaps(t *testing.T) {
	t.Run("a huge directory stops at the entry cap", func(t *testing.T) {
		f := newFakeFS(map[string]*fstest.MapFile{"w/x": {}})
		f.mode = modeWide
		m := Measurer{FS: f, Limits: testLimits()}
		got, err := m.Tree(context.Background(), []string{"/w"}, true)
		if err != nil || !got.AtLeast || got.Files != 100 {
			t.Fatalf("got %+v, %v; want 100 files and AtLeast", got, err)
		}
	})
	t.Run("an endless directory chain stops at the depth cap", func(t *testing.T) {
		f := newFakeFS(map[string]*fstest.MapFile{"w/x": {}})
		f.mode = modeLoop
		m := Measurer{FS: f, Limits: testLimits()}
		got, err := m.Tree(context.Background(), []string{"/w"}, true)
		if err != nil || !got.AtLeast {
			t.Fatalf("got %+v, %v; want AtLeast", got, err)
		}
		if f.visits > 10 {
			t.Errorf("visits = %d, the depth cap should stop the walk", f.visits)
		}
	})
	t.Run("a symlink loop is counted, never followed", func(t *testing.T) {
		f := newFakeFS(map[string]*fstest.MapFile{
			"w/loop": {Mode: fs.ModeSymlink, Data: []byte("/w")},
			"w/f":    {Data: []byte("ab")},
		})
		m := Measurer{FS: f, Limits: testLimits()}
		got, err := m.Tree(context.Background(), []string{"/w"}, true)
		if err != nil || got.Files != 2 || got.AtLeast {
			t.Fatalf("got %+v, %v; want 2 files", got, err)
		}
	})
}

func TestTreeFailures(t *testing.T) {
	t.Run("a permission error drops the measurement", func(t *testing.T) {
		f := newFakeFS(sampleTree())
		f.errs["/w/build/sub"] = errDenied
		m := Measurer{FS: f, Limits: testLimits()}
		if _, err := m.Tree(context.Background(), []string{"/w/build"}, true); !errors.Is(err, errDenied) {
			t.Fatalf("error = %v, want the permission error", err)
		}
	})
	t.Run("an expired deadline is an error", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
		defer cancel()
		<-ctx.Done()
		m := Measurer{FS: newFakeFS(sampleTree()), Limits: testLimits()}
		if _, err := m.Tree(ctx, []string{"/w/build"}, true); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want the deadline", err)
		}
	})
}

func TestExpandGlobs(t *testing.T) {
	files := sampleTree()
	files["w/.hidden"] = &fstest.MapFile{Data: []byte("x")}
	m := Measurer{FS: newFakeFS(files), Limits: testLimits(), Now: fixedNow}
	tests := []struct {
		name, in string
		want     []string
		bad      bool
	}{
		{"star skips hidden", "/w/*", []string{"/w/build", "/w/one.txt"}, false},
		{"double star is star", "/w/**", []string{"/w/build", "/w/one.txt"}, false},
		{"dot star", "/w/.*", []string{"/w/.hidden"}, false},
		{"suffix", "/w/*.txt", []string{"/w/one.txt"}, false},
		{"plain path", "/w/one.txt", []string{"/w/one.txt"}, false},
		{"no match", "/w/*.zip", nil, false},
		{"glob in directory part", "/*/build", nil, true},
		{"broken pattern", "/w/[", nil, true},
	}
	for _, tc := range tests {
		got, _, err := m.Expand([]string{tc.in})
		if tc.bad != (err != nil) || len(got) != len(tc.want) {
			t.Errorf("%s: got %v, %v", tc.name, got, err)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
			}
		}
	}
}

func TestExpandCap(t *testing.T) {
	m := Measurer{FS: newFakeFS(sampleTree()), Limits: Limits{MaxEntries: 1, MaxDepth: 4}, Now: fixedNow}
	got, atLeast, err := m.Expand([]string{"/w/*"})
	if err != nil || !atLeast || len(got) != 1 {
		t.Fatalf("got %v, %v, %v", got, atLeast, err)
	}
}
