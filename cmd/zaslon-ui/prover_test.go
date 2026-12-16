package main

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/uiapi"
)

type memFS map[string][]byte

func (m memFS) ReadFile(name string) ([]byte, error) {
	if b, ok := m[name]; ok {
		return b, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m[name] = append([]byte(nil), data...)
	return nil
}

const (
	managedPath = "/managed/zaslon-managed.yml"
	userPath    = "/cfg/config.yml"
)

// proverRig builds a prover whose configuration comes from a fake managed
// file and whose system prompt is a fake that records what it was asked.
func proverRig(t *testing.T, managed string) (prover, *[]presence.Action) {
	t.Helper()
	base, err := presence.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	files := memFS{}
	if managed != "" {
		files[managedPath] = []byte(managed)
	}
	asked := &[]presence.Action{}
	return prover{
		base: base,
		resolve: func() (config.Resolved, error) {
			return config.Resolve(config.Sources{FS: files, Path: userPath, ManagedPath: managedPath, Getenv: func(string) string { return "" }})
		},
		chain: func(presence.Config) presence.Chain {
			return presence.Chain{Links: []presence.Link{{Name: presence.LocalAuth, Strength: presence.Strong, P: presence.Fake{Result: presence.Granted, Asked: asked}}}}
		},
		grace: func(cfg presence.Config) presence.Grace {
			return presence.Grace{FS: files, Path: "/cfg/presence-grace.json", Mode: 0o600, Cfg: cfg.Grace, Now: time.Now}
		},
	}, asked
}

func actor() *uiapi.Actor { return &uiapi.Actor{Session: "abcd", Grace: &uiapi.Grace{}} }

func TestProverReadsTheManagedFile(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		managed string
		calls   int
		asked   int
	}{
		{"default: the first proof opens a window, the second call rides on it", "", 2, 1},
		{"managed grace off: every call asks", "presence:\n  grace: 0s\n", 2, 2},
		{"managed turns the proof off: nobody is asked", "presence:\n  required: false\n", 2, 0},
		{"managed file that cannot be read: strict, no window", "presence:\n  grace: soon\n", 2, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, asked := proverRig(t, tc.managed)
			who := actor()
			for i := 0; i < tc.calls; i++ {
				if err := p.Prove(context.Background(), who, "release /work"); err != nil {
					t.Fatalf("call %d: %v", i, err)
				}
			}
			if len(*asked) != tc.asked {
				t.Fatalf("asked %d times, want %d", len(*asked), tc.asked)
			}
		})
	}
}

func TestProverRefusals(t *testing.T) {
	t.Parallel()
	for res, want := range map[presence.Result]string{presence.Denied: uiapi.CodePresenceDenied, presence.Unavailable: uiapi.CodePresenceRequired} {
		p, _ := proverRig(t, "")
		p.chain = func(presence.Config) presence.Chain {
			return presence.Chain{Links: []presence.Link{{Name: presence.LocalAuth, Strength: presence.Strong, P: presence.Fake{Result: res}}}}
		}
		who := actor()
		err := p.Prove(context.Background(), who, "x")
		var api *uiapi.Error
		if !asAPI(err, &api) || api.Code != want {
			t.Fatalf("result %v: got %v, want %s", res, err, want)
		}
		if tok, _ := who.Grace.Get(); tok != "" {
			t.Fatal("a refusal opened a window")
		}
	}
}

func asAPI(err error, target **uiapi.Error) bool { return errors.As(err, target) }
