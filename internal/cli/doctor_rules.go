package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// rulesChecks reports the installed rules bundle. It adds nothing when none is
// installed. The "newer bundle" line appears only when `zaslon rules update
// --check` has recorded one: doctor itself never asks the network.
func (c doctorCmd) rulesChecks(cfg config.Config) []doctor.Check {
	store, err := c.rulesStore(cfg)
	if err != nil {
		return nil
	}
	st, ok, serr := store.State()
	if serr == nil && (!ok || st.Version == "") {
		return nil
	}
	return []doctor.Check{c.check(idRules, func(context.Context) doctor.Result {
		if serr != nil {
			return c.result(doctor.Warn, "zaslon.rules.unusable", "detail", serr.Error())
		}
		if _, _, lerr := store.Load(); lerr != nil {
			return c.result(doctor.Warn, "zaslon.rules.unusable", "detail", lerr.Error())
		}
		age := c.ageText(st.InstalledAt)
		if st.Available != "" {
			return c.result(doctor.OK, "zaslon.rules.newer", "version", st.Version, "age", age,
				"available", st.Available, "checked", c.ageText(st.CheckedAt))
		}
		return c.result(doctor.OK, "zaslon.rules.ok", "version", st.Version, "age", age)
	})}
}
