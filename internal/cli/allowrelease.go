package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/slashpath"
	"github.com/lukassto/zaslon/internal/version"
)

// `zaslon allow --dir PATH` and `zaslon allow --session ID` release a
// directory tree or one session: every ask inside it is lowered to an allow
// for a limited time. Like every command that weakens the guard it refuses in
// an agent session and asks on the terminal. `--ui-confirmed` is the form for
// an approval client that asked a person, with the same refusals as
// `learn --apply --ui-confirmed`, see learnui.go.

// Audit event of a created release, and the value of confirmed_by on a terminal.
const (
	eventReleaseCreate = "release_create"
	confirmedByCLI     = "cli"
)

// releaseSchema is the version of the JSON documents of `allow --ui-confirmed`.
const releaseSchema = 1

// releaseFlags are the flags that only a release takes.
type releaseFlags struct {
	dir, session string
	lifetime     time.Duration
	subagents    bool
	uiConfirmed  bool
	graceFd      int
}

// on says that the command creates a release.
func (r releaseFlags) on() bool { return r.dir != "" || r.session != "" }

// validRelease checks the flags of a release against the flags of a typed approval:
// exactly one scope, and none of the flags that belong to a typed approval.
func (f allowFlags) validRelease() bool {
	r := f.release
	switch {
	case !r.on():
		return r.lifetime == 0 && !r.subagents && !r.uiConfirmed && r.graceFd == 0
	case f.typedFlags(), r.dir != "" && r.session != "", r.badGrace():
		return false
	}
	return true
}

// badGrace says whether the grace descriptor is negative or given without
// --ui-confirmed, the only channel that has a presence check.
func (r releaseFlags) badGrace() bool {
	return r.graceFd < 0 || r.graceFd != 0 && !r.uiConfirmed
}

// typedFlags says whether a flag that only a typed approval takes is set.
func (f allowFlags) typedFlags() bool {
	return f.rule != "" || f.pack != "" || f.command != "" || f.shape != "" || f.project != "" || f.expires != 0 || f.remote
}

// releaseDoc is the release in the document a client reads with --ui-confirmed.
type releaseDoc struct {
	ID        string `json:"id"`
	Scope     string `json:"scope"`
	Expires   string `json:"expires"`
	Subagents bool   `json:"subagents"`
}

type releaseOut struct {
	Schema  int             `json:"schema"`
	Release releaseDoc      `json:"release"`
	Grace   *learn.GraceDoc `json:"grace,omitempty"`
}

// newRelease turns the flags into a release request.
func (c allowCmd) newRelease(r releaseFlags) (approval.NewRelease, error) {
	n := approval.NewRelease{TTL: r.lifetime, Release: approval.Release{Subagents: r.subagents}}
	if r.session != "" {
		n.Release.Session = audit.HashSession(r.session)
		return n, nil
	}
	dir, resolvedDir, err := c.releaseDir(r.dir)
	n.Release.Dir, n.Release.Real = dir, resolvedDir
	return n, err
}

// releaseDir returns the directory in the form the policy reads (absolute,
// clean, slashes) and, when links lead somewhere else, the resolved form. A
// directory that cannot be resolved is refused: a typo must not create a
// release that never matches, or one that matches something else later.
func (c allowCmd) releaseDir(dir string) (written, resolvedDir string, err error) {
	abs := dir
	if !filepath.IsAbs(abs) && !strings.HasPrefix(abs, "~") {
		abs = filepath.Join(c.Platform.Cwd, abs)
	}
	written, _ = slashpath.Resolve(abs, c.Platform.Cwd, c.Platform.Home)
	if c.EvalLinks == nil {
		return written, "", nil
	}
	native := filepath.Clean(expandHome(abs, c.Platform.Home))
	resolved, lerr := c.EvalLinks(native)
	if lerr != nil {
		return "", "", fmt.Errorf("the directory %s cannot be resolved: it must exist", dir)
	}
	if r, _ := slashpath.Resolve(resolved, "", c.Platform.Home); r != written {
		resolvedDir = r
	}
	return written, resolvedDir, nil
}

// expandHome replaces a leading "~" (alone, or followed by a path separator)
// with home. A "~" elsewhere is part of a name, for example the 8.3 short path
// C:\Users\RUNNER~1 on Windows, and must stay as it is.
func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		return home + p[1:]
	}
	return p
}

// releaseWhat says what a release covers, for the preview and the lists.
func releaseWhat(r approval.Release) string {
	if r.Session != "" {
		return "session " + r.Session
	}
	if r.Real != "" {
		return r.Dir + " (links resolved: " + r.Real + ")"
	}
	return r.Dir
}

func (c allowCmd) createRelease(su allowSetup, f allowFlags) int {
	n, err := c.newRelease(f.release)
	if err != nil {
		return c.releaseFail(f.release, learn.CodeInternal, err)
	}
	if f.release.uiConfirmed {
		return c.releaseUI(su, n, f.release)
	}
	if c.refuseAgent("allow", su.cfg) {
		return ExitFail
	}
	c.printf(c.Out, "cli.allow.release_preview", "what", releaseWhat(n.Release), "subagents", yesNo(n.Release.Subagents), "expires", ttlText(releaseTTL(n.TTL, su.ac), su.ac))
	if !c.ttyWeakenFor("allow", c.releasePresenceText(n), "cli.allow.release_confirm") {
		return ExitFail
	}
	a, err := c.storeRelease(su, n, confirmedByCLI, f.release.session)
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.release_created", "id", a.ID, "expires", a.Expires)
	return ExitOK
}

// releasePresenceText is what a system prompt says about a release.
func (c allowCmd) releasePresenceText(n approval.NewRelease) string {
	ac, err := c.approvalConfig()
	if err != nil {
		return c.Msg.Text("cli.presence.text.release", "what", releaseWhat(n.Release), "ttl", shortDuration(n.TTL))
	}
	return c.Msg.Text("cli.presence.text.release", "what", releaseWhat(n.Release), "ttl", shortDuration(releaseTTL(n.TTL, ac)))
}

// shortDuration writes 4h0m0s as 4h and 1h30m0s as 1h30m, for a prompt that a
// person reads.
func shortDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func releaseTTL(d time.Duration, ac approval.Config) time.Duration {
	if d == 0 {
		return ac.Release.Expiry.Default
	}
	return d
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// storeRelease stores the release and writes the audit entry. Without the
// entry there is no release: the entry is the record and, for a client, the
// rate limit.
func (c allowCmd) storeRelease(su allowSetup, n approval.NewRelease, by, sessionID string) (approval.Approval, error) {
	if !su.cfg.Audit.Enabled {
		return approval.Approval{}, errors.New(c.Msg.Text("cli.allow.err.audit_off"))
	}
	a, err := su.store.AddRelease(n, c.Now())
	if err != nil {
		return a, err
	}
	sink := c.openAudit(su.cfg)
	if sink == nil {
		_ = su.store.Revoke(a.ID)
		return a, errors.New(c.Msg.Text("cli.allow.err.audit_off"))
	}
	entry := audit.Entry{
		Version: 1, Event: eventReleaseCreate, Tool: "allow", Approval: a.ID, Preview: "expires " + a.Expires,
		Reason: approval.ReleaseReason(a.Release.Scope(), by), ZaslonVersion: version.Version, Project: a.Release.Dir,
	}
	// The log hashes the session id itself, so the entry shows the same hash as
	// every call of the session and a person can match them.
	entry.Session = sessionID
	if err := sink.Append(entry); err != nil {
		_ = su.store.Revoke(a.ID)
		return a, err
	}
	return a, nil
}

// releaseUI is `allow --dir|--session --ui-confirmed`: a release without the
// terminal question, for a client that asked a person. It answers with one
// JSON document. What this channel can and cannot prove is in learnui.go.
func (c allowCmd) releaseUI(su allowSetup, n approval.NewRelease, r releaseFlags) int {
	if name, ok := c.agentVar(su.cfg); ok {
		return c.releaseFailMsg(learn.CodeRefusedAgent, "cli.refuse_agent", "command", "allow", "variable", name)
	}
	if key, kv := c.uiChannelProblem(); key != "" {
		return c.releaseFailMsg(channelCode(key), key, kv...)
	}
	if c.factorActive() {
		return c.releaseFailMsg(learn.CodeFactorRequired, "cli.allow.err.factor_required")
	}
	if !su.cfg.Audit.Enabled {
		return c.releaseFailMsg(learn.CodeAuditOff, "cli.allow.err.audit_off")
	}
	if count, limit := c.uiReleases(su), su.ac.Release.UIMaxPerDay; count >= limit {
		return c.releaseFailMsg(learn.CodeRateLimited, "cli.allow.err.rate_limited", "count", itoa(count), "max", itoa(limit))
	}
	refusal, grace := c.uiPresence("allow", c.releasePresenceText(n), r.graceFd)
	if refusal.code != "" {
		return c.releaseFailMsg(refusal.code, refusal.key, refusal.kv...)
	}
	a, err := c.storeRelease(su, n, confirmedByUI, r.session)
	if err != nil {
		code := learn.CodeInternal
		if strings.Contains(err.Error(), "prune or revoke") {
			code = learn.CodeStoreFull
		}
		return c.releaseFailDoc(code, err)
	}
	return c.jsonOut(releaseOut{Schema: releaseSchema, Release: releaseDoc{ID: a.ID, Scope: a.Release.Scope(), Expires: a.Expires, Subagents: a.Release.Subagents}, Grace: grace}, ExitOK)
}

// uiReleases counts the releases a client created in the 24 hours before now.
// The audit log is the counter: it is chained, and the agent cannot write it.
// A log that cannot be read counts as the limit, which is the strict side.
func (c allowCmd) uiReleases(su allowSetup) int {
	path, err := c.auditPath(su.cfg)
	if err != nil {
		return su.ac.Release.UIMaxPerDay
	}
	n := 0
	_, err = audit.Scan(path, func(e audit.Entry) {
		if e.Event != eventReleaseCreate || !strings.HasSuffix(e.Reason, "."+confirmedByUI) {
			return
		}
		if t, perr := time.Parse(time.RFC3339Nano, e.Time); perr == nil && c.Now().Sub(t) < 24*time.Hour {
			n++
		}
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return su.ac.Release.UIMaxPerDay
	}
	return n
}

// releaseFail reports an error the way the form of the call wants it: as a
// document for a client, as a line for a person.
func (c allowCmd) releaseFail(r releaseFlags, code string, err error) int {
	if r.uiConfirmed {
		return c.releaseFailDoc(code, err)
	}
	return c.fail(err)
}

func (c allowCmd) releaseFailMsg(code, key string, kv ...string) int {
	return c.jsonOut(learn.ErrorOut{Schema: learn.Schema, Error: learn.ErrorBody{Code: code, Message: strings.TrimSpace(c.Msg.Text(key, kv...))}}, ExitFail)
}

func (c allowCmd) releaseFailDoc(code string, err error) int {
	return c.jsonOut(learn.ErrorOut{Schema: learn.Schema, Error: learn.ErrorBody{Code: code, Message: c.errText(err)}}, ExitFail)
}

// releaseRowKey picks the message of a release row of `allow list`.
func releaseRowKey(active bool) string {
	if active {
		return "cli.allow.row_release"
	}
	return "cli.allow.row_release_expired"
}

// releaseRow prints one release of `allow list`.
func (c allowCmd) releaseRow(a approval.Approval, active bool) {
	who := "main session"
	if a.Release.Subagents {
		who = "with subagents"
	}
	c.printf(c.Out, releaseRowKey(active), "id", a.ID, "expires", a.Expires, "what", releaseWhat(*a.Release), "who", who)
}
