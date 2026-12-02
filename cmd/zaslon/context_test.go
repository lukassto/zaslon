package main

import (
	"slices"
	"testing"
)

func TestNativeArgsWindowsForm(t *testing.T) {
	in := []string{"status", "--porcelain", "--git-dir=/c/p/.git", "--work-tree=/c/p", "--", "/c/p/src", "rel/x"}
	want := []string{"status", "--porcelain", `--git-dir=C:\p\.git`, `--work-tree=C:\p`, "--", `C:\p\src`, "rel/x"}
	if got := nativeArgs("windows", in); !slices.Equal(got, want) {
		t.Errorf("windows: %q, want %q", got, want)
	}
	if got := nativeArgs("linux", in); !slices.Equal(got, in) {
		t.Errorf("linux changed the arguments: %q", got)
	}
}
