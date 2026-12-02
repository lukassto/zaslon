package cli

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// protectionResult reports how well the audit log resists a rewrite: none,
// chain only, anchored or signed, see package anchor. The anchors it reads
// are the ones in the managed directory, the place an administrator or a root
// job writes and the agent cannot.
func (c doctorCmd) protectionResult(cfg config.Config) doctor.Result {
	acfg := c.anchorConfig()
	path, err := c.auditPath(cfg)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.audit.fix")}
	}
	var anchors []anchor.Anchor
	file := ""
	if c.Platform.ManagedConfig != "" {
		file = filepath.Join(filepath.Dir(c.Platform.ManagedConfig), acfg.Files.Anchors)
		if anchors, err = (anchor.FileStore{FS: c.FS, Path: file}).Load(); err != nil {
			return c.result(doctor.Fail, "zaslon.audit.protection.unreadable", "path", file, "error", err.Error())
		}
	}
	coll := anchor.NewCollector(anchors)
	_, err = audit.Scan(path, coll.Visit)
	exists := !errors.Is(err, fs.ErrNotExist)
	pub, _ := c.pinnedPub("")
	a := anchor.Assess(acfg, exists, anchor.Check(anchors, coll, pub), c.Now())
	days := itoa(int(acfg.MaxAge / (24 * time.Hour)))
	switch {
	case a.Level == anchor.LevelNone:
		return c.result(doctor.OK, "zaslon.audit.protection.none", "level", string(a.Level))
	case a.Level == anchor.LevelBroken:
		return c.result(doctor.Fail, "zaslon.audit.protection.broken", "level", string(a.Level), "path", file)
	case a.Level == anchor.LevelChain:
		return c.result(doctor.OK, "zaslon.audit.protection.chain", "level", string(a.Level))
	case a.Stale:
		return c.result(doctor.Warn, "zaslon.audit.protection.stale", "level", string(a.Level), "age", itoa(int(a.Age/(24*time.Hour))), "days", days)
	}
	return c.result(doctor.OK, "zaslon.audit.protection.ok", "level", string(a.Level), "path", file)
}
