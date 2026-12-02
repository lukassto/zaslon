package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// idCanary is the check of the decoy registry.
const idCanary = "zaslon.canary"

// canaryChecks returns the registry check, but only when there is a registry:
// a person who never planted a decoy sees no new line in the report. A
// registry that cannot even be listed still counts as one, because a damaged
// directory is exactly what the check is for.
func (c doctorCmd) canaryChecks(cfg config.Config) []doctor.Check {
	store, err := c.canaryStore(cfg)
	if err != nil {
		return nil
	}
	items, listErr := store.List()
	if listErr == nil && len(items) == 0 {
		return nil
	}
	return []doctor.Check{c.check(idCanary, func(context.Context) doctor.Result {
		items, err := store.List()
		if err != nil {
			return c.result(doctor.Warn, "zaslon.canary.corrupt", "error", c.errDetail(err))
		}
		return c.result(doctor.OK, "zaslon.canary.ok", "count", itoa(len(items)))
	})}
}
