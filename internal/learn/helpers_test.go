package learn

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
)

// logWriter appends entries to a real, hash-chained log at chosen times.
type logWriter struct {
	t    testing.TB
	path string
	cfg  audit.Config
	log  *audit.Log
	deps audit.Deps
	at   time.Time
}

func newLogWriter(t testing.TB, dir string) *logWriter {
	t.Helper()
	cfg, err := audit.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	w := &logWriter{t: t, path: filepath.Join(dir, "audit.jsonl"), cfg: cfg, deps: audit.SystemDeps(cfg)}
	w.deps.Clock = clockFunc(func() time.Time { return w.at })
	w.log, err = audit.New(w.path, cfg, w.deps)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

func (w *logWriter) add(at time.Time, e audit.Entry) {
	w.t.Helper()
	w.at = at
	if err := w.log.Append(e); err != nil {
		w.t.Fatal(err)
	}
}

// askRan appends an ask and the run that followed.
func (w *logWriter) askRan(id string, at time.Time) {
	w.t.Helper()
	w.add(at, audit.Entry{Event: "pre", Session: "s1", Verdict: "ask", Rule: rule, Shape: shape, Project: proj, ToolUse: id})
	w.add(at.Add(time.Second), audit.Entry{Event: "post", Session: "s1", ToolUse: id, Reason: "ran"})
}

// routine appends one ask that ran on each of n days before now.
func (w *logWriter) routine(prefix string, n int) {
	w.t.Helper()
	for i := 0; i < n; i++ {
		w.askRan(fmt.Sprintf("%s%d", prefix, i), now.AddDate(0, 0, -i-1))
	}
}

func testConfigs(t testing.TB) (Config, approval.Config) {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	ac, err := approval.DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg, ac
}

// memState is an in-memory StateFS.
type memState struct{ files map[string][]byte }

func (m *memState) ReadFile(name string) ([]byte, error) {
	if d, ok := m.files[name]; ok {
		return d, nil
	}
	return nil, fs.ErrNotExist
}

func (m *memState) WriteFile(name string, data []byte, _ fs.FileMode) error {
	m.files[name] = data
	return nil
}
