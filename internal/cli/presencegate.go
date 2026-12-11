package cli

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/presence"
)

// Codes of the JSON error document of a client call that no proof of presence
// backs. They join the codes of internal/learn.
const (
	codePresenceRequired = "presence_required"
	codePresenceDenied   = "presence_denied"
)

// eventPresence is the audit event of every presence check. A grace period on
// top of the configured timeout lets a system prompt end by itself first.
const (
	eventPresence = "presence"
	graceTimeout  = 5 * time.Second
)

// presenceSettings is the embedded configuration with what the managed file
// sets on top. A file that does not load leaves the strict defaults: a broken
// config never switches the proof off.
func (s shared) presenceSettings() (presence.Config, bool) {
	cfg, err := presence.DefaultConfig()
	if err != nil {
		return presence.Config{}, false
	}
	res, rerr := s.resolve(nil)
	if rerr != nil {
		cfg.Grace.Default = 0 // a managed file that cannot be read may have switched the window off
		return cfg, true
	}
	p := res.Config.Presence
	managedGrace := time.Duration(-1)
	if d, perr := time.ParseDuration(p.Grace); p.Grace != "" && perr == nil {
		managedGrace = d
	}
	cfg.Grace.Default = cfg.Grace.Window(managedGrace)
	if p.Required != nil && !*p.Required {
		cfg.Required = false
	}
	if p.TerminalStrength != "" {
		cfg.MinStrength.Terminal = presence.Strength(p.TerminalStrength)
	}
	if p.UIStrength != "" {
		cfg.MinStrength.UI = presence.Strength(p.UIStrength)
	}
	return cfg, true
}

// presenceChain is the providers of the platform in the order of the YAML.
func (s shared) presenceChain(cfg presence.Config) presence.Chain {
	if s.Presence == nil {
		return presence.Chain{}
	}
	return s.Presence(cfg)
}

// presenceText renders what the person is asked to approve.
func (s shared) presenceText(command, detail string) string {
	if detail != "" {
		return detail
	}
	return s.Msg.Text("cli.presence.text.command", "command", command)
}

// graceStore opens the record file of the grace windows.
func (s shared) graceStore(cfg presence.Config) presence.Grace {
	return presence.Grace{FS: s.FS, Path: filepath.Join(s.configRoot(), cfg.Grace.File), Mode: 0o600, Cfg: cfg.Grace, Now: s.Now}
}

// graceOn says whether a window can exist at all: it has a length and a place
// to be kept.
func (s shared) graceOn(cfg presence.Config) bool { return cfg.Grace.Default > 0 && s.FS != nil }

// ttyBind is the binding of the controlling terminal, "" without one.
func (s shared) ttyBind() string {
	if s.TTYBinding == nil {
		return ""
	}
	return s.TTYBinding()
}

// graceHolds says whether a window made on this terminal is still good for
// the strength this way of calling needs. via "factor" asks for a window that
// a code opened.
func (s shared) graceHolds(cfg presence.Config, via string, floor presence.Strength) bool {
	bind := s.ttyBind()
	if !s.graceOn(cfg) || bind == "" {
		return false
	}
	_, ok := s.graceStore(cfg).Valid(presence.KindTTY, bind, floor, via)
	return ok
}

// graceOpen records a strong proof on this terminal. A failure to write leaves
// no window and is not an error: the next command asks again.
func (s shared) graceOpen(cfg presence.Config, via string, strength presence.Strength) {
	if bind := s.ttyBind(); s.graceOn(cfg) && bind != "" {
		_, _ = s.graceStore(cfg).Grant(presence.KindTTY, bind, via, strength, cfg.Grace.Default)
	}
}

// graceDoc is a new grace token for a client.
func (s shared) graceDocOf(r presence.Record, token string) *learn.GraceDoc {
	return &learn.GraceDoc{Token: token, Expires: r.Expires.Format(time.RFC3339)}
}

// uiPresence is the proof for a client call without a terminal. fd is the
// descriptor of the grace token, 0 when the client does not use a window. It
// returns the refusal, with an empty code when the proof was given, and a new
// token when a window was opened.
func (s shared) uiPresence(command, detail string, fd int) (uiRefusal, *learn.GraceDoc) {
	cfg, valid := s.presenceSettings()
	if valid && cfg.Required && s.tokenGraceHolds(cfg, fd) {
		s.auditPresence(command, "granted.grace.token")
		return uiRefusal{}, nil
	}
	proof, ok, m := s.proveHuman(command, detail, false)
	switch {
	case ok:
		return uiRefusal{}, s.openTokenGrace(cfg, valid, proof, fd)
	case m.key == "cli.presence.denied":
		return uiRefusal{codePresenceDenied, message{"cli.presence.err.denied", []string{"provider", m.kv[3]}}}, nil
	}
	return uiRefusal{codePresenceRequired, message{"cli.presence.err.required", []string{"tried", m.kv[3]}}}, nil
}

// tokenGraceHolds says whether the token the client passed on fd opened a
// window that is still good.
func (s shared) tokenGraceHolds(cfg presence.Config, fd int) bool {
	if fd <= 0 || !s.graceOn(cfg) || s.GraceToken == nil {
		return false
	}
	token, err := s.GraceToken(fd)
	if err != nil || token == "" {
		return false
	}
	_, ok := s.graceStore(cfg).Valid(presence.KindToken, presence.TokenBind(token), cfg.MinStrength.UI, "")
	return ok
}

// message is a catalogue key with the values to fill in.
type message struct {
	key string
	kv  []string
}

// uiRefusal is the JSON refusal of a client call. An empty code means that
// the proof was given.
type uiRefusal struct {
	code string
	message
}

// openTokenGrace opens a window for a client that passed a descriptor and
// returns its token. It returns nil when the client did not ask, when the
// window is off, or when the proof is not a strong one.
func (s shared) openTokenGrace(cfg presence.Config, valid bool, proof presence.Proof, fd int) *learn.GraceDoc {
	if !valid || !cfg.Required || fd <= 0 || !s.graceOn(cfg) || proof.Strength != presence.Strong {
		return nil
	}
	g := s.graceStore(cfg)
	token, err := g.NewToken()
	if err != nil {
		return nil
	}
	rec, err := g.Grant(presence.KindToken, presence.TokenBind(token), proof.Provider, proof.Strength, cfg.Grace.Default)
	if err != nil || rec.Bind == "" {
		return nil
	}
	return s.graceDocOf(rec, token)
}

// requirePresence is the proof of a weakening command. terminal says that the
// person just answered on the controlling terminal. It prints the refusal
// itself and returns false for it, and it writes an audit entry for each
// outcome. An unreadable configuration refuses.
func (s shared) requirePresence(command, detail string, terminal bool) bool {
	_, ok, m := s.proveHuman(command, detail, terminal)
	if !ok && m.key != "" {
		s.printf(s.Err, m.key, m.kv...)
	}
	return ok
}

// proveHuman runs the chain. On a refusal it returns the key and values of the
// message that names it, with the error form the client channel needs in the
// key of the .err variant.
func (s shared) proveHuman(command, detail string, terminal bool) (proof presence.Proof, ok bool, refusal message) {
	cfg, valid := s.presenceSettings()
	if !valid {
		return proof, false, message{"cli.presence.none", []string{"command", command, "tried", "configuration"}}
	}
	if !cfg.Required {
		return proof, true, message{}
	}
	floor := cfg.MinStrength.UI
	chain := s.presenceChain(cfg)
	if terminal {
		floor = cfg.MinStrength.Terminal
	}
	if terminal && s.graceHolds(cfg, "", chain.Resolve(context.Background(), floor)) {
		s.auditPresence(command, "granted.grace.tty")
		return presence.Proof{Provider: "grace", Strength: cfg.MinStrength.Terminal}, true, message{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout+graceTimeout)
	defer cancel()
	proof, tried, err := chain.CheckAuto(ctx, presence.Action{Command: command, Text: s.presenceText(command, detail), Terminal: terminal}, floor)
	switch {
	case err == nil:
		s.auditPresence(command, "granted."+proof.Provider+"."+string(proof.Strength))
		if terminal {
			s.graceOpen(cfg, proof.Provider, proof.Strength)
		}
		return proof, true, message{}
	case errors.Is(err, presence.ErrDenied):
		s.auditPresence(command, "denied."+lastName(tried))
		return proof, false, message{"cli.presence.denied", []string{"command", command, "provider", lastName(tried)}}
	}
	s.auditPresence(command, "unavailable")
	return proof, false, message{"cli.presence.none", []string{"command", command, "tried", strings.Join(tried, ", ")}}
}

// lastName is the provider of the last entry of a tried list.
func lastName(tried []string) string {
	if len(tried) == 0 {
		return ""
	}
	name, _, _ := strings.Cut(tried[len(tried)-1], ":")
	return name
}

// auditPresence records the outcome of a check: the command and a reason code,
// never the text of the prompt.
func (s shared) auditPresence(command, reason string) {
	sink := s.openAudit(s.guardConfig())
	if sink == nil {
		return
	}
	if err := sink.Append(audit.Entry{Version: 1, Event: eventPresence, Tool: command, Reason: reason}); err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
	}
}
