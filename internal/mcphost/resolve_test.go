package mcphost

import (
	"errors"
	"testing"
)

func def(scope Scope, name, cmd string) Definition {
	return Definition{Scope: scope, Name: name, Command: cmd}
}

func TestResolve(t *testing.T) {
	user, project, local, managed := ScopeUser, ScopeProject, ScopeLocal, ScopeManaged
	for _, tc := range []struct {
		name     string
		defs     []Definition
		managed  bool
		server   string
		wantCmd  string
		shadowed int
		wantErr  error
	}{
		{"single user", []Definition{def(user, "gh", "u")}, false, "gh", "u", 0, nil},
		{"project beats user", []Definition{def(user, "gh", "u"), def(project, "gh", "p")}, false, "gh", "p", 1, nil},
		{"local beats project and user", []Definition{def(user, "gh", "u"), def(project, "gh", "p"), def(local, "gh", "l")}, false, "gh", "l", 2, nil},
		{"same name in two scopes, other name untouched", []Definition{def(user, "gh", "u"), def(project, "db", "p")}, false, "db", "p", 0, nil},
		{"managed is exclusive", []Definition{def(user, "gh", "u"), def(managed, "gh", "m")}, true, "gh", "m", 1, nil},
		{"managed hides user only servers", []Definition{def(user, "gh", "u")}, true, "gh", "", 0, ErrNotFound},
		{"unknown", []Definition{def(user, "gh", "u")}, false, "nope", "", 0, ErrNotFound},
		{"host normalizes the name", []Definition{def(user, "my server.v2", "u")}, false, "my_server_v2", "u", 0, nil},
		{"two names, one normalized name", []Definition{def(user, "a b", "1"), def(user, "a.b", "2")}, false, "a_b", "", 0, ErrAmbiguous},
		{"ambiguity in a hidden scope is harmless", []Definition{def(project, "a", "p"), def(user, "a b", "1"), def(user, "a.b", "2")}, false, "a", "p", 0, nil},
		{"name with a double underscore blocks its prefix", []Definition{def(user, "a", "1"), def(project, "a__b", "2")}, false, "a", "", 0, ErrAmbiguous},
		{"the double underscore name itself is not a tool prefix", []Definition{def(user, "a__b", "2")}, false, "a", "", 0, ErrAmbiguous},
		{"single underscore is harmless", []Definition{def(user, "a", "1"), def(user, "a_b", "2")}, false, "a", "1", 0, nil},
		{"case matters", []Definition{def(user, "GH", "u")}, false, "gh", "", 0, ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := NewSet(tc.defs, tc.managed).Resolve(tc.server)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err == nil && (res.Effective.Command != tc.wantCmd || len(res.Shadowed) != tc.shadowed) {
				t.Errorf("got %q with %d shadowed", res.Effective.Command, len(res.Shadowed))
			}
		})
	}
}

func TestEffectiveListsOnePerName(t *testing.T) {
	set := NewSet([]Definition{def(ScopeUser, "b", "1"), def(ScopeProject, "b", "2"), def(ScopeUser, "a", "3"), def(ScopeUser, "x y", "4"), def(ScopeUser, "x.y", "5")}, false)
	eff := set.Effective()
	got := make([]string, 0, len(eff))
	for _, d := range eff {
		got = append(got, d.Command)
	}
	if len(got) != 2 || got[0] != "3" || got[1] != "2" {
		t.Errorf("got %v", got)
	}
}

func TestServerOfTool(t *testing.T) {
	for in, want := range map[string]string{"mcp__gh__get_issue": "gh", "mcp__gh__": "gh", "Bash": "", "mcp__": "", "mcp__gh": "", "mcp____t": ""} {
		if got, _ := ServerOfTool(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
