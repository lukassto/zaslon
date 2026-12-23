package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/version"
)

// Check ids of the Zaslon layer. The host layer's ids start with "host.".
const (
	idConfig   = "zaslon.config"
	idPolicy   = "zaslon.policy"
	idFiles    = "zaslon.policy.files"
	idFacts    = "zaslon.facts"
	idState    = "zaslon.state"
	idAudit    = "zaslon.audit"
	idProtect  = "zaslon.audit.protection"
	idBinary   = "zaslon.binary"
	idUpdate   = "zaslon.update"
	idUser     = "zaslon.user"
	idHome     = "zaslon.home"
	idMonitor  = "zaslon.monitor"
	idManaged  = "zaslon.managed"
	idAuth     = "zaslon.auth"
	idMCP      = "zaslon.mcp"
	idMCPTrust = "zaslon.mcp-trust"
	idRules    = "zaslon.rules"
	idGrants   = "zaslon.grants"
)

// maxUpdateBody bounds the release document of the update check.
const maxUpdateBody = 256 << 10

func (c doctorCmd) check(id string, run func(context.Context) doctor.Result) doctor.Check {
	return doctor.Check{ID: id, Title: c.Msg.Text("doctor." + id + ".title"), Run: run}
}

// result builds a result from the templates doctor.<key>.detail and, unless
// the status is ok, doctor.<key>.fix.
func (c doctorCmd) result(status doctor.Status, key string, kv ...string) doctor.Result {
	r := doctor.Result{Status: status, Detail: c.Msg.Text("doctor."+key+".detail", kv...)}
	if status != doctor.OK {
		r.Fix = c.Msg.Text("doctor."+key+".fix", kv...)
	}
	return r
}

// homeCheck reports ZASLON_HOME. It is nil while the variable is unset.
func (c doctorCmd) homeCheck() *doctor.Check {
	if c.Platform.ZaslonHomeErr == nil && c.Platform.ZaslonHome == "" {
		return nil
	}
	ck := c.check(idHome, func(context.Context) doctor.Result {
		if err := c.homeError(); err != nil {
			return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.home.fix")}
		}
		return c.result(doctor.OK, "zaslon.home.ok", "path", c.Platform.ZaslonHome)
	})
	return &ck
}

// configFailure is the check that reports a config file that does not load.
func (c doctorCmd) configFailure(err error) doctor.Check {
	return c.check(idConfig, func(context.Context) doctor.Result {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.config.fix")}
	})
}

// zaslonChecks are the checks of Zaslon's own parts: policy, state, audit
// chain, binary and, only when update.check is true, the version.
func (c doctorCmd) zaslonChecks(res config.Resolved) []doctor.Check {
	cfg := res.Config
	checks := []doctor.Check{
		c.check(idConfig, func(context.Context) doctor.Result { return c.configResult(res) }),
		c.check(idPolicy, func(context.Context) doctor.Result { return c.policyResult(cfg) }),
		c.check(idFiles, func(context.Context) doctor.Result { return c.policyFilesResult(cfg) }),
		c.check(idFacts, func(context.Context) doctor.Result { return c.fileFactsResult(cfg) }),
		c.check(idState, func(context.Context) doctor.Result { return c.stateResult(cfg) }),
		c.check(idAudit, func(context.Context) doctor.Result { return c.auditResult(cfg) }),
		c.check(idProtect, func(context.Context) doctor.Result { return c.protectionResult(cfg) }),
		c.check(idBinary, func(context.Context) doctor.Result { return c.binaryResult() }),
		c.check(idUser, func(context.Context) doctor.Result { return c.userResult() }),
	}
	if cfg.Update.Check {
		checks = append(checks, c.check(idUpdate, func(ctx context.Context) doctor.Result { return c.updateResult(ctx, cfg) }))
	}
	checks = append(checks, c.check(idAuth, func(ctx context.Context) doctor.Result { return c.authResult(ctx, res.Config) }))
	checks = append(checks, c.check(idGrants, func(context.Context) doctor.Result { return c.grantsResult(cfg) }))
	checks = append(checks, c.check(idMCP, func(context.Context) doctor.Result { return c.mcpResult(cfg) }))
	checks = append(checks, c.check(idMCPTrust, func(context.Context) doctor.Result { return c.trustResult(cfg) }))
	checks = append(checks, c.rulesChecks(cfg)...)
	checks = append(checks, c.managedChecks()...)
	checks = append(checks, c.monitorChecks(res)...)
	checks = append(checks, c.redirectChecks(cfg)...)
	checks = append(checks, c.ownWrittenChecks(cfg)...)
	checks = append(checks, c.canaryChecks(cfg)...)
	return checks
}

func (c doctorCmd) configResult(res config.Resolved) doctor.Result {
	if !res.FileExists {
		return c.result(doctor.OK, "zaslon.config.default", "path", res.Path)
	}
	return c.result(doctor.OK, "zaslon.config.file", "path", res.Path)
}

func (c doctorCmd) policyResult(cfg config.Config) doctor.Result {
	if _, err := c.engine(cfg, true); err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.policy.fix")}
	}
	return c.result(doctor.OK, "zaslon.policy.ok", "preset", cfg.Preset)
}

// policyFilesResult lists every policy file with its authority and pin state.
// A file with user rights that does not load is a failure, because the hook asks
// for every call then. A project file that is not pinned or does not load is a
// warning: the engine ignores it.
func (c doctorCmd) policyFilesResult(cfg config.Config) doctor.Result {
	if c.PolicyFiles == nil {
		return c.result(doctor.OK, "zaslon.policy.files.none")
	}
	in, err := c.engineInputFor(cfg, false)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.policy.files.fix")}
	}
	files, err := c.PolicyFiles(in)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.policy.files.fix")}
	}
	if len(files) == 0 {
		return c.result(doctor.OK, "zaslon.policy.files.none")
	}
	status := doctor.OK
	items := make([]string, 0, len(files))
	for _, f := range files {
		items = append(items, c.policyFileItem(f))
		switch {
		case f.Loaded:
		case f.Authority != policy.AuthorityProject:
			status = doctor.Fail
		case status == doctor.OK:
			status = doctor.Warn
		}
	}
	res := doctor.Result{Status: status, Detail: strings.Join(items, "; ")}
	if status != doctor.OK {
		res.Fix = c.Msg.Text("doctor.zaslon.policy.files.fix")
	}
	return res
}

// fileFactsResult reads every declared file fact and says what it found. A file
// that is missing is a normal state: the tool of the person has not written it.
// A file that cannot be trusted is a warning, because its fact is then unknown
// and no relaxation applies. The guard itself keeps working.
func (c doctorCmd) fileFactsResult(cfg config.Config) doctor.Result {
	if c.FileFacts == nil {
		return c.result(doctor.OK, "zaslon.facts.none")
	}
	in, err := c.engineInputFor(cfg, false)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.facts.fix")}
	}
	facts, err := c.FileFacts(in, c.Platform.Home, c.projectDir())
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.facts.fix")}
	}
	if len(facts) == 0 {
		return c.result(doctor.OK, "zaslon.facts.none")
	}
	status := doctor.OK
	items := make([]string, 0, len(facts))
	for _, f := range facts {
		key := "doctor.zaslon.facts.item_false"
		switch {
		case f.Defect != "":
			key, status = "doctor.zaslon.facts.item_defect", doctor.Warn
		case f.Missing:
			key = "doctor.zaslon.facts.item_missing"
		case f.Holds:
			key = "doctor.zaslon.facts.item_holds"
		}
		items = append(items, c.Msg.Text(key, "name", f.Name, "path", f.Path, "defect", f.Defect))
	}
	res := doctor.Result{Status: status, Detail: strings.Join(items, "; ")}
	if status != doctor.OK {
		res.Fix = c.Msg.Text("doctor.zaslon.facts.fix")
	}
	return res
}

// policyFileItem is the line of one file in the policy files check.
func (c doctorCmd) policyFileItem(f policy.FileInfo) string {
	pin := "doctor.zaslon.policy.files.pin_none"
	switch {
	case !f.NeedsPin:
	case f.Pinned:
		pin = "doctor.zaslon.policy.files.pin_ok"
	default:
		pin = "doctor.zaslon.policy.files.pin_missing"
	}
	if f.Loaded {
		return c.Msg.Text("doctor.zaslon.policy.files.item_loaded",
			"path", f.Path, "authority", string(f.Authority), "pin", c.Msg.Text(pin), "rules", itoa(f.Rules))
	}
	return c.Msg.Text("doctor.zaslon.policy.files.item_failed",
		"path", f.Path, "authority", string(f.Authority), "pin", c.Msg.Text(pin), "problem", f.Problem)
}

func (c doctorCmd) stateResult(cfg config.Config) doctor.Result {
	dir, err := c.stateDir(cfg)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.state.fix")}
	}
	store, err := taint.Open(dir)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.state.fix")}
	}
	maxAge := time.Duration(cfg.Audit.RetentionDays) * 24 * time.Hour
	pruned, err := store.Prune(maxAge)
	if err != nil {
		return doctor.Result{Status: doctor.Warn, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.state.fix")}
	}
	return c.result(doctor.OK, "zaslon.state.ok", "dir", dir, "pruned", itoa(pruned), "days", itoa(cfg.Audit.RetentionDays))
}

func (c doctorCmd) auditResult(cfg config.Config) doctor.Result {
	path, err := c.auditPath(cfg)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.audit.fix")}
	}
	rep, err := audit.Verify(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return c.result(doctor.OK, "zaslon.audit.none", "path", path)
	case err != nil:
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.audit.fix")}
	case !rep.OK:
		return doctor.Result{
			Status: doctor.Fail,
			Detail: c.Msg.Text("doctor.zaslon.audit.broken.detail", "path", path, "line", itoa(rep.BadLine), "problem", rep.Problem),
			Fix:    c.Msg.Text("doctor.zaslon.audit.broken.fix"),
		}
	case rep.Truncated:
		return doctor.Result{
			Status: doctor.Warn,
			Detail: c.Msg.Text("doctor.zaslon.audit.truncated.detail", "path", path),
			Fix:    c.Msg.Text("doctor.zaslon.audit.truncated.fix"),
		}
	}
	return doctor.Result{
		Status: doctor.OK,
		Detail: c.Msg.Text("doctor.zaslon.audit.ok.detail", "path", path, "entries", itoa(rep.Entries)),
		Fix:    c.Msg.Text("doctor.zaslon.audit.ok.fix", "hash", rep.LastHash),
	}
}

func (c doctorCmd) binaryResult() doctor.Result {
	mgr, err := c.settingsManager()
	if err == nil {
		err = mgr.ValidateBinary(c.Platform.Binary, c.projectDir())
	}
	if err != nil {
		return doctor.Result{Status: doctor.Warn, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.binary.fix")}
	}
	return c.result(doctor.OK, "zaslon.binary.ok", "path", c.Platform.Binary)
}

// userResult warns when the process runs as root. The policy counts /root as a
// system directory, so a project below it is judged like system files and
// ordinary clean-ups ask more often than for a regular user.
func (c doctorCmd) userResult() doctor.Result {
	if c.Platform.Root {
		return c.result(doctor.Warn, "zaslon.user.root")
	}
	return c.result(doctor.OK, "zaslon.user.ok")
}

// release is the part of the release document the update check reads.
type release struct {
	Tag string `json:"tag_name"`
}

// updateResult asks for the latest release. It runs only in doctor and only
// when update.check is true, and a failure is a warning, never a failure.
func (c doctorCmd) updateResult(ctx context.Context, cfg config.Config) doctor.Result {
	if c.Fetcher == nil {
		return c.result(doctor.Warn, "zaslon.update.unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.UpdateTimeout())
	defer cancel()
	body, err := c.Fetcher.Get(ctx, cfg.Update.URL, maxUpdateBody)
	if err != nil {
		return doctor.Result{Status: doctor.Warn, Detail: c.Msg.Text("doctor.zaslon.update.failed.detail", "error", err.Error()), Fix: c.Msg.Text("doctor.zaslon.update.failed.fix")}
	}
	var rel release
	if err := json.Unmarshal(body, &rel); err != nil || rel.Tag == "" {
		return c.result(doctor.Warn, "zaslon.update.unreadable")
	}
	if trimV(rel.Tag) == trimV(version.Version) {
		return c.result(doctor.OK, "zaslon.update.current", "version", version.Version)
	}
	return c.result(doctor.Warn, "zaslon.update.newer", "latest", rel.Tag, "version", version.Version)
}

func trimV(s string) string {
	if len(s) > 0 && s[0] == 'v' {
		return s[1:]
	}
	return s
}

// grantsResult reads the grants file. A file that cannot be trusted is a
// warning: no grant applies, which only keeps the rules at their verdicts.
func (c doctorCmd) grantsResult(cfg config.Config) doctor.Result {
	gc, err := c.grantConfig()
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.grants.broken.fix")}
	}
	store, err := c.grantStore(cfg, gc)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.grants.broken.fix")}
	}
	list, err := store.List()
	if err != nil {
		return c.result(doctor.Warn, "zaslon.grants.broken", "path", c.grantPath(cfg, gc), "error", c.errText(err))
	}
	if len(list) == 0 {
		return c.result(doctor.OK, "zaslon.grants.none")
	}
	active, commands := 0, 0
	for _, g := range list {
		if g.Active(c.Now()) {
			active++
			if g.IsCommand() {
				commands++
			}
		}
	}
	switch {
	case commands > 0 && cfg.Grant.CommandsEnabled:
		return c.result(doctor.OK, "zaslon.grants.commands_on", "count", itoa(active), "expired", itoa(len(list)-active), "commands", itoa(commands))
	case commands > 0:
		return c.result(doctor.OK, "zaslon.grants.commands_ignored", "count", itoa(active), "expired", itoa(len(list)-active), "commands", itoa(commands))
	}
	return c.result(doctor.OK, "zaslon.grants.ok", "count", itoa(active), "expired", itoa(len(list)-active))
}
