package app

import (
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
	"github.com/lukassto/zaslon/internal/policy"
)

// eventMCPTrust is the audit event of every change of a trust record. It is
// never "pre", so the ask statistics and the learn index do not count it.
const eventMCPTrust = "mcp-trust"

// Files of the trust in the state directory, and the files of the host that
// define servers. The hook, the commands and the evaluation harness name them
// here, so they cannot disagree.
const (
	TrustFileName         = "mcp-trust.json"
	TrustKeyName          = "mcp-trust.key"
	IdentityCacheName     = "mcp-identity-cache.json"
	HostUserConfigName    = ".claude.json"
	HostManagedConfigName = "managed-mcp.json"
)

// Trust is what the hook needs to honour a person's trust in a server.
type Trust struct {
	Store *mcp.TrustStore
	Host  *TrustHost
	Now   func() time.Time
}

// TrustSetup is what [OpenTrust] puts together.
type TrustSetup struct {
	// Files reads and writes the state and the host files. Pins and trust use
	// the same file system, so a test can fake all of it.
	Files    HostFiles
	StateDir string
	// Home is the home directory of the host user. ManagedDir is the folder of
	// the managed settings of the platform, empty when it has none.
	Home       string
	ManagedDir string
	// ConfigDir is the value of CLAUDE_CONFIG_DIR of the host process, empty
	// when it is not set. The host keeps its per-user file there instead of in
	// the home directory, see [HostUserFile].
	ConfigDir string
	// Key is the key of the identity digests, nil when none exists.
	Key    []byte
	Host   mcphost.Limits
	Limits mcp.Limits
	Now    func() time.Time
	Locker mcp.Locker
}

// OpenTrust builds the trust store and the host lookup for one state directory.
func OpenTrust(t TrustSetup) *Trust {
	host := &TrustHost{Resolver: NewHostResolver(t.Files, filepath.Join(t.StateDir, IdentityCacheName), t.Key, t.Host)}
	host.UserFile, host.UserFileErr = HostUserFile(t.Home, t.ConfigDir)
	if t.ManagedDir != "" {
		host.ManagedFile = filepath.Join(t.ManagedDir, HostManagedConfigName)
	}
	store := mcp.OpenTrust(t.Files, filepath.Join(t.StateDir, TrustFileName), t.Limits, t.Now)
	if t.Locker != nil {
		store.WithLocker(t.Locker)
	}
	return &Trust{Store: store, Host: host, Now: t.Now}
}

// HostUserFile is where the host keeps its per-user config file. Claude Code
// stores its configuration, and with it .claude.json, in the directory that
// CLAUDE_CONFIG_DIR names and in the home directory when the variable is not
// set. The documentation asks for an absolute path. A relative one is not
// resolved here, because the hook would have to guess the directory the host
// resolved it against: it is an error, so trusted servers ask instead of being
// matched against another file than the host reads.
func HostUserFile(home, configDir string) (string, error) {
	switch {
	case configDir == "":
		return filepath.Join(home, HostUserConfigName), nil
	case filepath.IsAbs(configDir):
		return filepath.Join(configDir, HostUserConfigName), nil
	}
	return "", ErrRelativeConfigDir
}

// GrantRequest is one decision of a person to trust a server.
type GrantRequest struct {
	Server  string
	Found   HostServer
	Classes []string
	Expiry  time.Duration
	// Project is the project root a project or local record is bound to.
	Project string
	Via     string
}

// Grant writes the record of a decision and returns it with the audit action.
// The terminal command and the evaluation harness both end here, so a record
// of the harness is the one a person would have made.
func (t *Trust) Grant(r GrantRequest) (mcp.TrustRecord, string, error) {
	id := r.Found.Identity()
	rec := mcp.TrustRecord{
		Server: r.Server, Classes: r.Classes, Via: r.Via,
		Identity: mcp.TrustIdentity{Kind: mcp.IdentityKindConfig, Scope: id.Scope, Source: id.Source, Digest: id.Digest, Summary: id.Summary},
	}
	if id.Scope == string(mcphost.ScopeProject) || id.Scope == string(mcphost.ScopeLocal) {
		rec.Project = r.Project
	}
	return t.Store.Grant(rec, r.Expiry)
}

// TrustAuditEntry is the audit entry of a change of a record: the action code
// in the rule field, who did it in the reason field, the server as the tool
// and the id, scope and digest prefix as the preview. It holds no launch line
// and no value of the environment.
func TrustAuditEntry(action, actor string, rec mcp.TrustRecord) audit.Entry {
	return audit.Entry{Version: audit.FormatVersion, Event: eventMCPTrust, Tool: rec.Server, Rule: action, Reason: actor, Preview: rec.AuditPreview()}
}

// trustRecords returns the trust of this process and the live records of a
// server for a project. It reads nothing from the host files, and it returns
// nothing when trust is off, cannot be opened or the file does not load: the
// server then keeps the default it had without trust.
func (e *Evaluator) trustRecords(m *MCP, server, project string) (*Trust, []mcp.TrustRecord) {
	t, err := m.trust()
	if err != nil {
		e.report(err)
		return nil, nil
	}
	if t == nil || t.Store == nil || t.Host == nil || t.Now == nil || m.Policy == nil || !m.Policy.Trust().On() {
		return nil, nil
	}
	file, err := t.Store.Load()
	if err != nil {
		// A trust file that does not load is ignored as a whole.
		e.report(err)
		return nil, nil
	}
	return t, file.ForServer(server, project)
}

// trustOutcome compares the records of the server with the identity the host
// config gives it now, and writes the state changes the comparison calls for.
// Without records, or with trust switched off, the answer is empty and nothing
// has been read from the host files.
func (e *Evaluator) trustOutcome(m *MCP, server, project string) mcp.TrustOutcome {
	t, recs := e.trustRecords(m, server, project)
	if len(recs) == 0 {
		return mcp.TrustOutcome{}
	}
	id, err := t.Host.Identity(server, project)
	if err != nil {
		e.report(err)
		id = nil
	}
	out := mcp.EvaluateTrust(recs, id, t.Now())
	e.markTrust(t, out, id)
	return out
}

// markTrust suspends or expires the records that the outcome names, once, and
// audits each change that this process made.
func (e *Evaluator) markTrust(t *Trust, o mcp.TrustOutcome, id *mcp.Identity) {
	action := mcp.ActionSuspend
	if o.Mark == mcp.StateExpired {
		action = mcp.ActionExpire
	}
	seen := ""
	if id != nil {
		seen = mcp.DigestPrefix(id.Digest)
	}
	for _, r := range o.Marks {
		rec, done, err := t.Store.Suspend(r.ID, o.Mark, seen)
		e.report(err)
		if done {
			e.record(TrustAuditEntry(action, mcp.ActorHook, rec))
		}
	}
}

// trustAsk is the ask that a record causes, or false when the call has none.
// A verdict that is not an ask is left alone: an explicit deny of the policy
// stays a deny, and a server the user allowed by default stays allowed.
func (e *Evaluator) trustAsk(r mcp.Result, o mcp.TrustOutcome, tool string) (policy.Decision, bool) {
	if r.Rule == mcp.RuleRule || r.Verdict != mcp.Ask {
		return policy.Decision{}, false
	}
	switch {
	case o.Rule != "":
		return policy.Decision{Verdict: policy.Ask, RuleID: o.Rule, Reason: e.trustReason(o, r.Server, tool)}, true
	case o.Active != nil && !o.Lifts(r.Class) && (r.Class == mcp.ClassRead || r.Class == mcp.ClassWrite):
		return policy.Decision{
			Verdict: policy.Ask, RuleID: mcp.RuleTrust,
			Reason: e.d.Msg.Text("app.mcp.trust_class", "tool", tool, "server", r.Server, "class", string(r.Class)),
		}, true
	}
	return policy.Decision{}, false
}

func (e *Evaluator) trustReason(o mcp.TrustOutcome, server, tool string) string {
	switch o.Rule {
	case mcp.RuleTrustExpired:
		return e.d.Msg.Text("app.mcp.trust_expired", "tool", tool, "server", server)
	case mcp.RuleTrustIdentityChanged:
		return e.d.Msg.Text("app.mcp.trust_identity_changed", "tool", tool, "server", server, "old", o.Old.Identity.Summary)
	}
	return e.d.Msg.Text("app.mcp.trust_identity_unavailable", "tool", tool, "server", server)
}

// pinUnderTrust pins a new tool, or a new input field, of a server that a
// person trusted, when the trust grants the class of the tool. The hook never
// sees descriptions, so asking for every new read tool would add questions
// that no check by the person could answer. It reports whether it pinned.
func (e *Evaluator) pinUnderTrust(m *MCP, o mcp.TrustOutcome, class mcp.Class, server, tool string, keys []string) bool {
	if !o.Lifts(class) {
		return false
	}
	changed, err := m.Pins.Adopt(server, tool, keys)
	e.report(err)
	if changed {
		e.record(TrustAuditEntry(mcp.ActionPinLearned, mcp.ActorHook, *o.Active))
	}
	return err == nil
}
