package cli

import (
	"encoding/json"
	"sync"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/taint/provenance"
)

// A hook process lives a few milliseconds and most calls need neither the
// value tracker nor the audit log nor the pin lock. These wrappers open the
// real thing on the first use, so a call that needs none of them pays for
// none of them. A failed open behaves like the feature being off, with the
// note on stderr that the eager open printed.

// lazyProvenance opens the value tracker on first use.
type lazyProvenance struct {
	once sync.Once
	open func() app.Provenance
	p    app.Provenance
}

func (l *lazyProvenance) get() app.Provenance {
	l.once.Do(func() { l.p = l.open() })
	return l.p
}

func (l *lazyProvenance) Record(session, tool string, response json.RawMessage, input map[string]any) error {
	if p := l.get(); p != nil {
		return p.Record(session, tool, response, input)
	}
	return nil
}

func (l *lazyProvenance) Check(session, tool, projectDir string, input map[string]any) ([]provenance.Hit, error) {
	if p := l.get(); p != nil {
		return p.Check(session, tool, projectDir, input)
	}
	return nil, nil
}

func (l *lazyProvenance) LearnPrompt(session, prompt string) error {
	if p := l.get(); p != nil {
		return p.LearnPrompt(session, prompt)
	}
	return nil
}

func (l *lazyProvenance) Escalates(k provenance.Kind) bool {
	if p := l.get(); p != nil {
		return p.Escalates(k)
	}
	return false
}

// lazyAudit opens the audit log on the first entry.
type lazyAudit struct {
	once sync.Once
	open func() app.AuditSink
	sink app.AuditSink
}

func (l *lazyAudit) Append(e audit.Entry) error {
	l.once.Do(func() { l.sink = l.open() })
	if l.sink == nil {
		return nil
	}
	return l.sink.Append(e)
}

// lazyLocker builds the lock configuration of the taint store when a lock is
// first taken, which a call that changes no pin never does.
type lazyLocker struct{}

func (lazyLocker) Lock(path string) (func(), error) {
	cfg, err := taint.DefaultConfig()
	if err != nil {
		return nil, err
	}
	return taint.SystemDeps(cfg).Locker.Lock(path)
}

var _ mcp.Locker = lazyLocker{}
