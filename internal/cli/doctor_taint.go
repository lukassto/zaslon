package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

const idOwnWritten = "zaslon.taint-own-written"

// ownWrittenChecks returns the doctor check for taint.own_written_files, only
// when it is on: the setting loosens the guard, so it is never reported as
// plain ok.
func (c doctorCmd) ownWrittenChecks(cfg config.Config) []doctor.Check {
	if !cfg.Taint.OwnWrittenFiles {
		return nil
	}
	return []doctor.Check{c.check(idOwnWritten, func(context.Context) doctor.Result {
		return c.result(doctor.Warn, "zaslon.taint-own-written")
	})}
}
