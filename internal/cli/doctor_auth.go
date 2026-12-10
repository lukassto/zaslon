package cli

import (
	"context"

	"github.com/lukassto/zaslon/internal/auth"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/doctor"
	"github.com/lukassto/zaslon/internal/presence"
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
	case !st.Enabled && c.terminalIsWeak():
		return c.result(doctor.Warn, "zaslon.auth.weak_terminal")
	case !st.Enabled:
		return c.result(doctor.OK, "zaslon.auth.off")
	case st.Method == auth.MethodTOTP && !svc.Vault.Protected():
		return c.result(doctor.Warn, "zaslon.auth.weak", "store", svc.Vault.Name())
	}
	return c.result(doctor.OK, "zaslon.auth.on", "method", st.Method)
}

// terminalIsWeak says that a command typed on a terminal would be confirmed by
// the plain yes alone: the proof is required, and no strong provider is
// available on this machine or the managed file allows the weak one. A script
// that opens a pseudo terminal can type that yes.
func (c doctorCmd) terminalIsWeak() bool {
	cfg, valid := c.presenceSettings()
	if !valid || !cfg.Required {
		return false
	}
	ctx := context.Background()
	return c.presenceChain(cfg).Resolve(ctx, cfg.MinStrength.Terminal) == presence.Weak
}
