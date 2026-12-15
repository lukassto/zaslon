package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/mcp"
	"github.com/lukassto/zaslon/internal/mcphost"
)

// Names of the MCP trust files, see [app.TrustFileName].
const (
	mcpTrustFileName   = app.TrustFileName
	mcpTrustKeyName    = app.TrustKeyName
	hostUserConfigName = app.HostUserConfigName
	daySuffix          = "d"
	// envClaudeConfigDir is the variable by which Claude Code moves its
	// configuration directory and with it the per-user .claude.json.
	envClaudeConfigDir = "CLAUDE_CONFIG_DIR"
)

// hostFiles gives the identity lookup its stat token. The real file system has
// one; any other gets a token made from the content, which is slower and as
// exact.
func (s shared) hostFiles() app.HostFiles {
	if f, ok := s.FS.(app.HostFiles); ok {
		return f
	}
	return contentTokenFiles{s.FS}
}

type contentTokenFiles struct{ FileSystem }

func (c contentTokenFiles) StatToken(name string) (int64, string, error) {
	data, err := c.ReadFile(name)
	if err != nil {
		return 0, "", err
	}
	sum := sha256.Sum256(data)
	return int64(len(data)), hex.EncodeToString(sum[:]), nil
}

// trustStack is the trust store and the host lookup. The hook only reads the
// key; a command that a person runs creates it with create set.
func (s shared) trustStack(c config.Config, cat *mcp.Catalog, pol *mcp.Policy, create bool) (*app.Trust, error) {
	dir, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		return nil, err
	}
	if pol != nil {
		lim.MaxConfigBytes = pol.Trust().MaxConfigBytes
	}
	keyPath := filepath.Join(dir, mcpTrustKeyName)
	var key []byte
	if create {
		key, err = mcp.EnsureTrustKey(s.FS, keyPath, lim.MinKeyBytes)
	} else {
		// A missing or damaged key leaves the lookup without a way to make a
		// digest, so every identity is unavailable and trusted servers ask.
		key, _ = mcp.LoadTrustKey(s.FS, keyPath, lim.MinKeyBytes)
	}
	if err != nil {
		return nil, err
	}
	setup := app.TrustSetup{
		Files: s.hostFiles(), StateDir: dir, Home: s.Platform.Home, ConfigDir: s.Getenv(envClaudeConfigDir), Key: key, Host: lim,
		Limits: cat.Limits, Now: s.Now, Locker: lazyLocker{},
	}
	if s.Platform.ManagedConfig != "" {
		setup.ManagedDir = filepath.Dir(s.Platform.ManagedConfig)
	}
	return app.OpenTrust(setup), nil
}

// trustFlags are the flags of `mcp trust`.
type trustFlags struct {
	classes    string
	expires    string
	project    string
	configured bool
	prune      bool
}

// trust is `zaslon mcp trust`: it binds a person's trust to the definition
// the host starts a server from. It changes what the hook allows without a
// question, so it refuses in an agent session and asks on the terminal.
func (c mcpCmd) trust(args []string) int {
	fl := c.newFlags("mcp trust")
	var f trustFlags
	fl.StringVar(&f.classes, "classes", "read,write", "")
	fl.StringVar(&f.expires, "expires", "", "")
	fl.StringVar(&f.project, "project", "", "")
	fl.BoolVar(&f.configured, "configured", false, "")
	fl.BoolVar(&f.prune, "prune", false, "")
	names, done, code := c.parseMixed(fl, args)
	if done {
		return code
	}
	if f.prune {
		return c.prune()
	}
	if f.configured == (len(names) > 0) || len(names) > 1 {
		return c.usageError("cli.usage.mcp", "")
	}
	if c.refuseAgent("mcp trust", c.guardConfig()) {
		return ExitFail
	}
	env, code := c.trustEnv(f)
	if env == nil {
		return code
	}
	if f.configured {
		return env.configured()
	}
	return env.one(names[0])
}

// parseMixed parses flags that come before or after the server name, so
// `mcp trust gh --expires 10d` works as people type it. It returns the
// positional arguments.
func (c mcpCmd) parseMixed(fl *flag.FlagSet, args []string) (names []string, done bool, code int) {
	for {
		if done, code = c.parse(fl, args, "cli.usage.mcp"); done {
			return nil, true, code
		}
		if fl.NArg() == 0 {
			return names, false, ExitOK
		}
		names = append(names, fl.Arg(0))
		args = fl.Args()[1:]
	}
}

// trustEnv is what one run of `mcp trust` works with.
type trustEnv struct {
	c       mcpCmd
	trust   *app.Trust
	pol     *mcp.Policy
	project string
	classes []string
	expiry  time.Duration
}

func (c mcpCmd) trustEnv(f trustFlags) (*trustEnv, int) {
	res, err := c.resolve(nil)
	if err != nil {
		return nil, c.fail(err)
	}
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return nil, c.fail(err)
	}
	pol, err := c.loadMCP(res.Config, cat)
	if err != nil {
		return nil, c.fail(err)
	}
	if !pol.Trust().On() {
		c.printf(c.Err, "cli.mcp.trust_disabled")
		return nil, ExitFail
	}
	classes, err := parseClasses(f.classes)
	if err != nil {
		return nil, c.usageError("cli.usage.mcp", err.Error())
	}
	expiry, err := parseExpiry(f.expires, pol.Trust())
	if err != nil {
		return nil, c.usageError("cli.usage.mcp", err.Error())
	}
	stack, err := c.trustStack(res.Config, cat, pol, true)
	if err != nil {
		return nil, c.fail(err)
	}
	project := f.project
	if project == "" {
		project = c.projectDir()
	}
	return &trustEnv{c: c, trust: stack, pol: pol, project: project, classes: classes, expiry: expiry}, ExitOK
}

func parseClasses(list string) ([]string, error) {
	var out []string
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if !mcp.Grantable(name) {
			return nil, errors.New("--classes takes read and write only: danger and unknown tools always ask")
		}
		out = append(out, name)
	}
	return out, nil
}

// parseExpiry reads a Go duration or a number of days ("30d"). Empty is the
// default of the policy, and a longer time than the policy allows is an error.
func parseExpiry(text string, t mcp.TrustSettings) (time.Duration, error) {
	if text == "" {
		return t.DefaultExpiry, nil
	}
	var d time.Duration
	if days, ok := strings.CutSuffix(text, daySuffix); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n <= 0 {
			return 0, errors.New("--expires is not a duration")
		}
		d = time.Duration(n) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(text); err != nil || d <= 0 {
			return 0, errors.New("--expires is not a duration")
		}
	}
	if d > t.MaxExpiry {
		return 0, errors.New("--expires is longer than trust.max_expiry (" + t.MaxExpiry.String() + ")")
	}
	return d, nil
}

// one trusts the server a person named.
func (e *trustEnv) one(name string) int {
	server := mcphost.NormalizeName(name)
	found, err := e.trust.Host.Server(server, e.project)
	if err != nil {
		e.c.printf(e.c.Err, "cli.mcp.trust_not_found", "server", server, "error", e.c.errText(err))
		return ExitFail
	}
	return e.offer(server, found)
}

// configured offers every server the host config defines for the project, the
// ones a person already trusts with this definition excepted.
func (e *trustEnv) configured() int {
	servers, skipped, err := e.trust.Host.Configured(e.project)
	if err != nil {
		return e.c.fail(err)
	}
	file, err := e.trust.Store.Load()
	if err != nil {
		return e.c.fail(err)
	}
	if skipped > 0 {
		e.c.printf(e.c.Out, "cli.mcp.configured_skipped", "count", itoa(skipped))
	}
	offered := 0
	for _, s := range servers {
		server := mcphost.NormalizeName(s.Entry.Name)
		if e.trusted(file, server, s) {
			continue
		}
		offered++
		if e.offer(server, s) != ExitOK {
			return ExitFail
		}
	}
	if offered == 0 {
		e.c.printf(e.c.Out, "cli.mcp.configured_none")
	}
	return ExitOK
}

func (e *trustEnv) trusted(file mcp.TrustFile, server string, s app.HostServer) bool {
	id := s.Identity()
	for _, r := range file.ForServer(server, e.project) {
		if r.State == mcp.StateActive && !r.Expired(e.c.Now()) && r.Identity.Scope == id.Scope && r.Identity.Digest == id.Digest {
			return true
		}
	}
	return false
}

// offer shows the definition, asks on the terminal and writes the record. The
// launch line is shown in full because it is what the host will start.
func (e *trustEnv) offer(server string, s app.HostServer) int {
	id := s.Identity()
	question := e.c.Msg.Text("cli.mcp.trust_question", "server", server, "scope", id.Scope, "source", id.Source,
		"line", id.Summary, "classes", strings.Join(e.classes, ","), "expires", e.c.Now().Add(e.expiry).UTC().Format(time.DateOnly))
	if !e.c.confirmWith("mcp trust", question) {
		return ExitFail
	}
	rec, action, err := e.trust.Grant(app.GrantRequest{Server: server, Found: s, Classes: e.classes, Expiry: e.expiry, Project: e.project, Via: mcp.ActorTTY})
	if err != nil {
		return e.c.fail(err)
	}
	e.c.auditTrust(action, rec)
	classes := strings.Join(rec.Classes, ",")
	if action == mcp.ActionExtend {
		e.c.printf(e.c.Out, "cli.mcp.trust_extended", "server", server, "classes", classes, "until", rec.Expires, "id", rec.ID)
	} else {
		e.c.printf(e.c.Out, "cli.mcp.trusted", "server", server, "classes", classes, "until", rec.Expires, "id", rec.ID)
	}
	return ExitOK
}

// auditTrust records a change that a person made on the terminal.
func (c mcpCmd) auditTrust(action string, rec mcp.TrustRecord) {
	sink := c.openAudit(c.guardConfig())
	if sink == nil {
		return
	}
	if err := sink.Append(app.TrustAuditEntry(action, mcp.ActorTTY, rec)); err != nil {
		c.printf(c.Err, "cli.hook.warning", "error", c.errText(err))
	}
}

// untrust ends the trust in a server, by name or record id. It only removes
// what the hook allows, so it needs no confirmation.
func (c mcpCmd) untrust(args []string) int {
	fl := c.newFlags("mcp untrust")
	if done, code := c.parse(fl, args, "cli.usage.mcp"); done {
		return code
	}
	if fl.NArg() != 1 {
		return c.usageError("cli.usage.mcp", "")
	}
	store, code := c.trustStore()
	if store == nil {
		return code
	}
	gone, err := store.Revoke(fl.Arg(0))
	if err != nil {
		return c.fail(err)
	}
	for _, r := range gone {
		c.auditTrust(mcp.ActionRevoke, r)
	}
	if len(gone) == 0 {
		c.printf(c.Out, "cli.mcp.nothing", "server", fl.Arg(0))
		return ExitOK
	}
	c.printf(c.Out, "cli.mcp.untrusted", "count", itoa(len(gone)), "server", fl.Arg(0))
	return ExitOK
}

// prune removes the records that no longer count: expired, suspended and revoked.
func (c mcpCmd) prune() int {
	store, code := c.trustStore()
	if store == nil {
		return code
	}
	gone, err := store.Prune()
	if err != nil {
		return c.fail(err)
	}
	for _, r := range gone {
		if r.State == mcp.StateActive { // ran out by time, nobody noticed yet
			c.auditTrust(mcp.ActionExpire, r)
		}
	}
	c.printf(c.Out, "cli.mcp.pruned", "count", itoa(len(gone)))
	return ExitOK
}

func (c mcpCmd) trustStore() (*mcp.TrustStore, int) {
	res, err := c.resolve(nil)
	if err != nil {
		return nil, c.fail(err)
	}
	cat, err := mcp.DefaultCatalog()
	if err != nil {
		return nil, c.fail(err)
	}
	dir, err := c.stateDir(res.Config)
	if err != nil {
		return nil, c.fail(err)
	}
	return mcp.OpenTrust(c.FS, filepath.Join(dir, mcpTrustFileName), cat.Limits, c.Now).WithLocker(lazyLocker{}), ExitOK
}

// trustColumn is the state of the trust in a server for `mcp list`.
func trustColumn(recs []mcp.TrustRecord, now time.Time) string {
	best := "none"
	for _, r := range recs {
		switch {
		case r.State == mcp.StateActive && !r.Expired(now):
			return "active until " + r.Expires
		case r.State == mcp.StateSuspended:
			best = "suspended"
		case r.State == mcp.StateExpired || (r.State == mcp.StateActive && r.Expired(now)):
			if best == "none" {
				best = "expired"
			}
		}
	}
	return best
}
