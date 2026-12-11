package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/lukassto/zaslon/internal/auth"
	"github.com/lukassto/zaslon/internal/presence"
)

// requireFactor is the second check of a weakening command, run after the
// person said yes on the terminal. With no factor enabled and none required it
// passes the factor part. With one enabled, the code is read from /dev/tty
// without echo and counts as the proof of presence. When the managed file
// requires the factor and none is enabled, it refuses: a missing or deleted
// state never switches a mandatory factor off. Without a factor, the proof of
// presence is asked from the providers of internal/presence, and the command
// refuses when none gives it. detail is the text of the action for the prompt.
func (s shared) requireFactor(command string, detail ...string) bool {
	factor, ok := s.checkFactor(command)
	switch {
	case !ok:
		return false
	case factor:
		// A code that only the person holds is a stronger proof than any
		// prompt, so it stands for the proof of presence.
		s.auditPresence(command, "granted.factor.strong")
		return true
	}
	return s.requirePresence(command, strings.Join(detail, ""), true)
}

// checkFactor runs the possession factor. The first result says that a code
// was checked and passed, the second that the command may go on.
func (s shared) checkFactor(command string) (used, ok bool) {
	ctx := context.Background()
	svc, st, err := s.factorState(ctx)
	if err != nil {
		s.printf(s.Err, "cli.error", "error", err.Error())
		return false, false
	}
	if !st.Enabled {
		if s.authRequired() {
			s.printf(s.Err, "cli.auth.required_off", "command", command)
			return false, false
		}
		return false, true
	}
	cfg, valid := s.presenceSettings()
	if valid && cfg.Required && s.graceHolds(cfg, "factor", presence.Strong) {
		s.auditPresence(command, "granted.grace.factor")
		return true, true
	}
	passed := s.askFactor(ctx, command, "cli.auth.prompt_"+st.Method, svc.Verify)
	if passed && valid && cfg.Required {
		s.graceOpen(cfg, "factor", presence.Strong)
	}
	return true, passed
}

// factorState opens the possession factor and reads whether it is on.
func (s shared) factorState(ctx context.Context) (auth.Service, auth.State, error) {
	svc, err := s.authService(ctx)
	if err != nil {
		return auth.Service{}, auth.State{}, err
	}
	st, err := svc.State()
	if err != nil {
		return auth.Service{}, auth.State{}, err
	}
	return svc, st, nil
}

// ttyWeaken is ttyAnswer for a command that weakens protection: after the yes
// it asks for the possession factor too.
func (s shared) ttyWeaken(command, promptKey string, kv ...string) bool {
	return s.ttyWeakenFor(command, "", promptKey, kv...)
}

// ttyWeakenFor is ttyWeaken with the text that a system prompt shows for the
// action, for example "release ~/work for 4h".
func (s shared) ttyWeakenFor(command, detail, promptKey string, kv ...string) bool {
	return s.ttyAnswer(command, promptKey, kv...) && s.requireFactor(command, detail)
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
