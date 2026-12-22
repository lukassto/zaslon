package uiapp

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/toolclass"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
	"github.com/lukassto/zaslon/internal/uilog"
)

// Paths are the places the backend reads and writes, resolved by `zaslon ui`.
type Paths struct {
	StateDir   string
	AuditFile  string
	ConfigDir  string
	PolicyFile string
	LogFile    string
	// ConfigFile is the guard config file that holds taint.trusted_hosts. Empty
	// means config.yml in ConfigDir.
	ConfigFile string
	// AnchorFile is the anchor store of the managed directory, empty on a platform without one.
	AnchorFile string
}

// Prover asks for the proof of human presence for a change that the backend
// writes itself. It returns a uiapi error with the code presence_required or
// presence_denied. A strong proof opens the grace window held by the actor.
type Prover interface {
	Prove(ctx context.Context, who *uiapi.Actor, action string) error
}

// TaintStore is the part of the taint store of the guard that the dashboard
// uses: the sessions that are untrusted, the release of one, and the record
// of when a trusted host pattern last let a fetch pass. The same store type
// serves the hook and `zaslon taint clear`, so a release here removes exactly
// what the command removes.
type TaintStore interface {
	List() ([]taint.Entry, error)
	Release(ref string) (string, error)
	TrustedUse() (map[string]int64, error)
}

// Files is the file access of the backend.
type Files interface {
	approval.FS
	// List returns the names of the files in a directory, empty for a missing one.
	List(dir string) ([]string, error)
	// Remove deletes a file, used to keep the policy history at its cap.
	Remove(name string) error
}

// Deps is everything the backend needs from the world.
type Deps struct {
	Index       *uidata.Store
	Run         Runner
	Prover      Prover
	Paths       Paths
	Approvals   *approval.Store
	ApprovalCfg approval.Config
	Files       Files
	// Taint is the taint store of the guard. Nil means the dashboard cannot see
	// taint state, and releases are refused.
	Taint TaintStore
	// Grants is the service of the Grants tab. Nil means the tab is unavailable.
	Grants *GrantsDeps
	// Audit appends an entry for a change that the guard commands do not record.
	Audit   func(event string) error
	Log     *uilog.Logger
	LogCfg  uilog.Config
	Now     func() time.Time
	Version string
	// Msg words the cards. Nil means the built-in English catalogue.
	Msg messages.Messages
	// TempDir makes a private directory and returns the function that removes it.
	TempDir func(pattern string) (string, func(), error)
}

// Backend implements uiapi.Reads and uiapi.Writes.
type Backend struct {
	cfg  Config
	deps Deps
	hub  *hub
	// trustMu serialises the read, change and write of the trusted hosts list.
	trustMu sync.Mutex
	// grantMu serialises the read, change and write of the grants file.
	grantMu sync.Mutex
	// classes are the classes of unlisted tools, to name the tool that a class stands in for.
	classes map[string]toolclass.Class
	// probe keeps the last measured hook latency, see hookprobe.go.
	probe struct {
		mu      sync.Mutex
		at      time.Time
		samples []float64
	}
}

var (
	_ uiapi.Reads  = (*Backend)(nil)
	_ uiapi.Writes = (*Backend)(nil)
)

// New builds the backend.
func New(cfg Config, deps Deps) *Backend {
	if deps.Msg == nil {
		if c, err := messages.Default(); err == nil {
			deps.Msg = c
		}
	}
	b := &Backend{cfg: cfg, deps: deps}
	if tc, err := toolclass.DefaultConfig(); err == nil {
		b.classes = tc.Classes
	}
	b.hub = newHub(cfg.Live.Buffer)
	return b
}

func (b *Backend) logf(event string, kv ...any) {
	if b.deps.Log == nil {
		return
	}
	fields := make([]uilog.F, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			fields = append(fields, uilog.F{Key: k, Value: kv[i+1]})
		}
	}
	b.deps.Log.Log(slog.LevelWarn, event, fields...)
}

// indexStatus maps the state of the index to the API type.
func (b *Backend) indexStatus() uiapi.IndexStatus {
	st := b.deps.Index.Status()
	out := uiapi.IndexStatus{State: st.State, Entries: st.Entries, ChainOK: st.ChainOK, Message: st.Message}
	if st.IndexedUntil != "" {
		v := st.IndexedUntil
		out.IndexedUntil = &v
	}
	return out
}

// Session returns the state of the index for the session info.
func (b *Backend) Session(context.Context) (uiapi.IndexStatus, error) { return b.indexStatus(), nil }

func itoa(n int) string { return strconv.Itoa(n) }
