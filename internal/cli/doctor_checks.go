package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/version"
)

// Check ids of the Zaslon layer. The host layer's ids start with "host.".
const (
	idConfig  = "zaslon.config"
	idPolicy  = "zaslon.policy"
	idState   = "zaslon.state"
	idAudit   = "zaslon.audit"
	idProtect = "zaslon.audit.protection"
	idBinary  = "zaslon.binary"
	idUpdate  = "zaslon.update"
	idUser    = "zaslon.user"
	idMonitor = "zaslon.monitor"
	idManaged = "zaslon.managed"
	idAuth    = "zaslon.auth"
	idMCP     = "zaslon.mcp"
	idRules   = "zaslon.rules"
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
	checks = append(checks, c.check(idMCP, func(context.Context) doctor.Result { return c.mcpResult(cfg) }))
	checks = append(checks, c.rulesChecks(cfg)...)
	checks = append(checks, c.managedChecks()...)
	checks = append(checks, c.monitorChecks(res)...)
	checks = append(checks, c.redirectChecks(cfg)...)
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
