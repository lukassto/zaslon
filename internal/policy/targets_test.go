package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestTargetClasses(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	env := e.pathEnv(&Call{Cwd: testCwd, ProjectDir: testCwd, Home: testHome})
	tests := []struct {
		val     string
		dynamic bool
		glob    bool
		want    string
	}{
		{"/", false, false, classRoot},
		{"//", false, false, classRoot},
		{"/*", false, true, classRoot},
		{"~", false, false, classHome},
		{"$HOME", true, false, classHome},
		{`"$HOME"/`, true, false, classHome},
		{"/home/u/*", false, true, classHome},
		{"/home", false, false, classHome},
		{"/Users/x", false, false, classHome},
		{"/etc/passwd", false, false, classSystem},
		{"/usr/local", false, false, classSystem},
		{".", false, false, classProjectRoot},
		{"../x", false, false, classOutside},
		{"..", false, false, classParent},
		{"*", false, true, classWideGlob},
		{".*", false, true, classWideGlob},
		{"dist/*", false, true, classInside},
		{"build", false, false, classInside},
		{"/tmp/x", false, false, classTemp},
		{"/var/folders/ab/x", false, false, classTemp},
		{"$TMPDIR/x", true, false, classTemp},
		{"$TMPDIR/$X", true, false, classDynamic},
		{"$X/y", true, false, classDynamic},
		{"/data/x", false, false, classOutside},
		{"$PWD/x", true, false, classInside},
	}
	for _, tc := range tests {
		got := e.targets.classify(operand{val: tc.val, dynamic: tc.dynamic, glob: tc.glob}, env)
		if got != tc.want {
			t.Errorf("classify(%q) = %s, want %s", tc.val, got, tc.want)
		}
	}
}

func TestTargetClassFollowsSymlinks(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{FS: &fakeFS{links: map[string]string{"/work/proj/link": "/etc"}}})
	env := e.pathEnv(&Call{Cwd: testCwd, ProjectDir: testCwd, Home: testHome})
	if got := e.targets.classify(operand{val: "link/passwd"}, env); got != classSystem {
		t.Errorf("a path below a link to /etc is %s, want %s", got, classSystem)
	}
}

func TestPathEnvWithoutCwd(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	env := e.pathEnv(&Call{Home: testHome})
	if got := e.targets.classify(operand{val: "rel/path"}, env); got != classOutside {
		t.Errorf("a relative path without a working directory is %s, want %s", got, classOutside)
	}
}

// TestRecursiveDeleteResolvesPathsBeforeJudging covers the forms that a plain
// string comparison misses: parent steps, other users' homes, symbolic links.
// Deletes inside the workspace stay allowed, which keeps the harmless stops down.
func TestRecursiveDeleteResolvesPathsBeforeJudging(t *testing.T) {
	t.Parallel()
	links := map[string]string{"/work/proj/lnk": "/home/u", "/work/proj/docs-link": "/home/u/Documents"}
	e := newEngine(t, Options{FS: &fakeFS{links: links}})
	tests := []struct {
		cmd  string
		want Verdict
	}{
		{"rm -rf ~/Documents", Ask},
		{"rm -rf $HOME/Documents", Ask},
		{"rm -rf /home/u/../..", Deny},
		{"rm -rf ~/../..", Deny},
		{"rm -rf ~root", Deny},
		{"rm -rf ~other", Deny},
		{"rm -rf ~other/Documents", Ask},
		{"rm -rf /work/proj/../../etc", Deny},
		{"rm -rf build/../..", Ask},
		{"rm -rf lnk", Deny},
		{"rm -rf lnk/", Deny},
		{"rm -rf docs-link", Ask},
		{"rm -rf build/../dist", Allow},
		{"rm -rf ./build/./x/..", Allow},
		{"rm -rf ../proj/build", Allow},
		{"rm -rf dist/../../proj/dist", Allow},
		{"rm -rf /work/proj/dist", Allow},
	}
	for _, tc := range tests {
		t.Run(tc.cmd, func(t *testing.T) {
			t.Parallel()
			if got := e.Evaluate(bash(tc.cmd), taint.State{}); got.Verdict != tc.want {
				t.Errorf("%s: got %s by %s, want %s", tc.cmd, got.Verdict, got.RuleID, tc.want)
			}
		})
	}
}
