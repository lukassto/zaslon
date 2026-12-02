package cli

import (
	"context"
	"errors"
	"io/fs"
	"strconv"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// worldWritable is the permission bit that lets any user change a file.
const worldWritable fs.FileMode = 0o002

// managedChecks reports the managed config file. A machine without the file
// sees no new line, because most installations never use one.
func (c doctorCmd) managedChecks() []doctor.Check {
	path := c.Platform.ManagedConfig
	if path == "" {
		return nil
	}
	info, err := c.SettingsFS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return []doctor.Check{c.check(idManaged, func(context.Context) doctor.Result {
		return c.managedResult(path, info, err)
	})}
}

func (c doctorCmd) managedResult(path string, info fs.FileInfo, statErr error) doctor.Result {
	if statErr != nil {
		return c.result(doctor.Warn, "zaslon.managed.unreadable", "path", path, "error", c.errText(statErr))
	}
	if c.Platform.GOOS != "windows" && info.Mode().Perm()&worldWritable != 0 {
		return c.result(doctor.Warn, "zaslon.managed.writable", "path", path)
	}
	res, err := config.Resolve(config.Sources{FS: c.FS, ManagedPath: path})
	if err != nil {
		return c.result(doctor.Warn, "zaslon.managed.unreadable", "path", path, "error", c.errText(err))
	}
	return c.result(doctor.OK, "zaslon.managed.ok", "path", path, "lock", strconv.FormatBool(res.Locked()))
}
