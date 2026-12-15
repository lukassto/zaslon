package mcphost

import (
	"errors"
	"testing"
)

func TestResolveEntry(t *testing.T) {
	user := Entry{Scope: ScopeUser, Name: "gh", Digest: "u"}
	proj := Entry{Scope: ScopeProject, Name: "gh", Digest: "p"}
	local := Entry{Scope: ScopeLocal, Name: "gh", Digest: "l"}
	bad := Entry{Scope: ScopeUser, Name: "bad", Invalid: true}
	tests := []struct {
		name    string
		entries []Entry
		managed bool
		server  string
		want    string
		err     error
	}{
		{"user only", []Entry{user}, false, "gh", "u", nil},
		{"project beats user", []Entry{user, proj}, false, "gh", "p", nil},
		{"local beats project", []Entry{user, proj, local}, false, "gh", "l", nil},
		{"managed hides the others", []Entry{user, {Scope: ScopeManaged, Name: "gh", Digest: "m"}}, true, "gh", "m", nil},
		{"managed file without the server", []Entry{user}, true, "gh", "", ErrNotFound},
		{"unknown name", []Entry{user}, false, "other", "", ErrNotFound},
		{"invalid entry has no identity", []Entry{bad}, false, "bad", "", ErrInvalid},
		{"name that the host normalises", []Entry{{Scope: ScopeUser, Name: "my.srv", Digest: "n"}}, false, "my_srv", "n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveEntry(tt.entries, tt.managed, tt.server)
			if !errors.Is(err, tt.err) || got.Digest != tt.want {
				t.Errorf("got %q, %v; want %q, %v", got.Digest, err, tt.want, tt.err)
			}
		})
	}
}
