package slashpath

import (
	"errors"
	"strings"
	"testing"
)

func TestGlobContains(t *testing.T) {
	const home = "/home/u"
	tests := []struct {
		name, pattern, p string
		fold             bool
		want             bool
	}{
		{"the directory itself", "~/ws/acme", "/home/u/ws/acme", false, true},
		{"below it", "~/ws/acme", "/home/u/ws/acme/repo/src", false, true},
		{"a sibling with the same prefix", "~/ws/acme", "/home/u/ws/acme-old/repo", false, false},
		{"the parent", "~/ws/acme", "/home/u/ws", false, false},
		{"another home", "~/ws/acme", "/home/other/ws/acme", false, false},
		{"absolute pattern", "/srv/data", "/srv/data/x", false, true},
		{"star in one segment", "~/ws/*/app", "/home/u/ws/team/app/src", false, true},
		{"star does not cross a slash", "~/ws/*/app", "/home/u/ws/a/b/app", false, false},
		{"question mark", "~/ws/r?po", "/home/u/ws/repo/x", false, true},
		{"class", "~/ws/[ab]x", "/home/u/ws/bx", false, true},
		{"class miss", "~/ws/[ab]x", "/home/u/ws/cx", false, false},
		{"double star in the middle", "~/ws/**/app", "/home/u/ws/a/b/c/app/x", false, true},
		{"double star matches nothing", "~/ws/**/app", "/home/u/ws/app", false, true},
		{"double star at the end", "~/ws/**", "/home/u/ws", false, true},
		{"double star miss", "~/ws/**/app", "/home/u/ws/a/b", false, false},
		{"root pattern", "/", "/anything", false, true},
		{"unclean path", "~/ws/acme", "/home/u/ws/x/../acme/repo", false, true},
		{"relative path is never inside", "~/ws/acme", "ws/acme", false, false},
		{"case differs", "~/WS/acme", "/home/u/ws/acme", false, false},
		{"case folded", "~/WS/acme", "/home/u/ws/acme", true, true},
		{"windows path", "C:/Users/me/ws", `c:\Users\me\ws\app`, true, true},
		{"trailing slash in pattern", "~/ws/acme/", "/home/u/ws/acme/a", false, true},
	}
	for _, tc := range tests {
		g, err := CompileGlob(tc.pattern, home, tc.fold)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := g.Contains(tc.p); got != tc.want {
			t.Errorf("%s: %q contains %q = %v, want %v", tc.name, tc.pattern, tc.p, got, tc.want)
		}
	}
}

func TestCompileGlobErrors(t *testing.T) {
	tests := []struct {
		name, pattern, home string
		want                error
	}{
		{"relative", "ws/acme", "/home/u", ErrGlobNotRooted},
		{"dot", ".", "/home/u", ErrGlobNotRooted},
		{"empty", "", "/home/u", ErrGlobNotRooted},
		{"tilde without home", "~/ws", "", ErrGlobNoHome},
		{"tilde user is not home", "~root/ws", "/home/u", ErrGlobNotRooted},
		{"bad class", "/a/[b", "/home/u", ErrGlobBad},
		{"bad escape", `/a/b\`, "/home/u", ErrGlobBad},
		{"parent step", "/a/../b/../..", "/home/u", nil}, // cleaned away before the check
		{"nul", "/a\x00b", "/home/u", ErrGlobBad},
	}
	for _, tc := range tests {
		_, err := CompileGlob(tc.pattern, tc.home, false)
		if (tc.want == nil && err != nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestGlobLiteralAndRebase(t *testing.T) {
	g, err := CompileGlob("~/ws/*/app", "/home/u", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := g.Literal(); got != "/home/u/ws" {
		t.Errorf("Literal = %q", got)
	}
	r := g.Rebase("/mnt/real/ws")
	if !r.Contains("/mnt/real/ws/x/app/y") || r.Contains("/home/u/ws/x/app") {
		t.Error("Rebase did not move the literal part")
	}
	plain, _ := CompileGlob("/a/b", "", false)
	if plain.Literal() != "/a/b" || !plain.Rebase("/c").Contains("/c/d") {
		t.Error("a pattern without wildcards is all literal")
	}
	root, _ := CompileGlob("/", "", false)
	if root.Literal() != "/" {
		t.Errorf("root literal = %q", root.Literal())
	}
}

// TestGlobIsLinear shows that a hostile pattern cannot make a match explode.
func TestGlobIsLinear(t *testing.T) {
	g, err := CompileGlob("/"+strings.Repeat("**/", 40)+"x", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if g.Contains("/" + strings.Repeat("a/", 200) + "y") {
		t.Error("matched")
	}
}

func FuzzGlob(f *testing.F) {
	f.Add("~/ws/**/app", "/home/u/ws/a/app/x", true)
	f.Add("/a/[b-", "/a/b", false)
	f.Add("/**/**/**", "/x/y/z", false)
	f.Add(`C:\Users\*\ws`, `c:\Users\me\ws\x`, true)
	f.Fuzz(func(t *testing.T, pattern, p string, fold bool) {
		g, err := CompileGlob(pattern, "/home/u", fold)
		if err != nil {
			return
		}
		in := g.Contains(p)
		// Contains is a pure function of its inputs.
		if g.Contains(p) != in {
			t.Fatal("not deterministic")
		}
		// A path below a contained path is contained too, the whole point of a tree.
		if in && !g.Contains(strings.TrimSuffix(p, "/")+"/child") && Rooted(p) {
			t.Fatalf("%q contains %q but not its child", pattern, p)
		}
		// Rebasing onto its own literal part changes nothing.
		if g.Rebase(g.Literal()).Contains(p) != in {
			t.Fatalf("rebase onto the literal part changed the match of %q for %q", p, pattern)
		}
	})
}
