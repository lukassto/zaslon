package cli

import (
	"context"
	"errors"

	"github.com/lukassto/zaslon/internal/auth"
)

// requireFactor is the second check of a weakening command, run after the
// person said yes on the terminal. With no factor enabled and none required it
// passes. With one enabled, the code is read from /dev/tty without echo. When
// the managed file requires the factor and none is enabled, it refuses: a
// missing or deleted state never switches a mandatory factor off.
func (s shared) requireFactor(command string) bool {
	ctx := context.Background()
	svc, err := s.authService(ctx)
	if err != nil {
		s.printf(s.Err, "cli.error", "error", err.Error())
		return false
	}
	st, err := svc.State()
	if err != nil {
		s.printf(s.Err, "cli.error", "error", err.Error())
		return false
	}
	if !st.Enabled {
		if s.authRequired() {
			s.printf(s.Err, "cli.auth.required_off", "command", command)
			return false
		}
		return true
	}
	return s.askFactor(ctx, command, "cli.auth.prompt_"+st.Method, svc.Verify)
}

// ttyWeaken is ttyAnswer for a command that weakens protection: after the yes
// it asks for the possession factor too.
func (s shared) ttyWeaken(command, promptKey string, kv ...string) bool {
	return s.ttyAnswer(command, promptKey, kv...) && s.requireFactor(command)
}

// askFactor reads one code or passphrase and hands it to check. It turns the
// errors into messages and writes an audit entry for each outcome.
func (s shared) askFactor(ctx context.Context, command, promptKey string, check func(context.Context, string) error) bool {
	code, ok := s.readSecret(command, s.Msg.Text(promptKey))
	if !ok {
		return false
	}
	err := check(ctx, code)
	var locked *auth.LockedError
	switch {
	case err == nil:
		s.auditAuth(command, "auth.ok")
		return true
	case errors.As(err, &locked):
		s.auditAuth(command, "auth.locked")
		s.printf(s.Err, "cli.auth.locked", "command", command, "until", locked.Until.UTC().Format("15:04:05"))
	case errors.Is(err, auth.ErrReplay):
		s.auditAuth(command, "auth.replay")
		s.printf(s.Err, "cli.auth.replay", "command", command)
	case errors.Is(err, auth.ErrWrongCode):
		s.auditAuth(command, "auth.wrong")
		s.printf(s.Err, "cli.auth.wrong", "command", command)
	default:
		s.printf(s.Err, "cli.error", "error", err.Error())
	}
	return false
}
