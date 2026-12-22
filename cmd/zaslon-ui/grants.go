package main

import (
	"os"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/grant"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/uiapp"
)

// claudeConfigEnv names the folder of the host settings when it is not the default.
const claudeConfigEnv = "CLAUDE_CONFIG_DIR"

// grantsDeps builds the grant service the command line builds: the same
// limits, the same file in the state directory and the same refusal of the
// places that hold the guard's own files. A configuration that does not load
// leaves the tab unavailable instead of unguarded.
func grantsDeps(o options, paths uiapp.Paths) *uiapp.GrantsDeps {
	gc, err := grant.DefaultConfig()
	if err != nil {
		return nil
	}
	msg, err := messages.Default()
	if err != nil {
		return nil
	}
	home, _ := os.UserHomeDir()
	protected := []string{o.configDir, o.stateDir, o.zaslon, filepath.Dir(o.managedConfig), os.Getenv(claudeConfigEnv)}
	env := grant.ScopeEnv{Home: filepath.ToSlash(home), EvalLinks: evalLinks, IsDir: isDir}
	for _, p := range protected {
		if p != "" && p != "." {
			env.Protected = append(env.Protected, filepath.ToSlash(p))
		}
	}
	svc := app.GrantService{
		Config: gc, Store: grant.Open(osfs.FS{}, filepath.Join(paths.StateDir, gc.FileName), gc),
		Scope: env, Audit: auditSink{path: o.auditFile}, Msg: msg, Now: time.Now, By: "ui",
	}
	return &uiapp.GrantsDeps{Service: svc, Home: filepath.ToSlash(home), Entries: entries}
}

func evalLinks(p string) (string, error) {
	r, err := filepath.EvalSymlinks(p)
	return filepath.ToSlash(r), err
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// entries names what a directory holds.
func entries(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// auditSink opens the audit log for each entry, as the other writes of the dashboard do.
type auditSink struct{ path string }

func (a auditSink) Append(e audit.Entry) error {
	l, err := audit.Open(a.path)
	if err != nil {
		return err
	}
	return l.Append(e)
}
