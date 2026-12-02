package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/auth"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
)

// authResult reports the possession factor. Off is fine unless the managed
// file requires it. A TOTP secret in the plain file store is a warning: it
// stops less than the keychain.
func (c doctorCmd) authResult(ctx context.Context, cfg config.Config) doctor.Result {
	svc, err := c.authService(ctx)
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.auth.fix")}
	}
	st, err := svc.State()
	if err != nil {
		return doctor.Result{Status: doctor.Fail, Detail: c.errDetail(err), Fix: c.Msg.Text("doctor.zaslon.auth.fix")}
	}
	switch {
	case !st.Enabled && cfg.Auth.Required:
		return c.result(doctor.Fail, "zaslon.auth.required_off")
	case !st.Enabled:
		return c.result(doctor.OK, "zaslon.auth.off")
	case st.Method == auth.MethodTOTP && !svc.Vault.Protected():
		return c.result(doctor.Warn, "zaslon.auth.weak", "store", svc.Vault.Name())
	}
	return c.result(doctor.OK, "zaslon.auth.on", "method", st.Method)
}
