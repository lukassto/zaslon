package main

import (
	"context"
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uiapp"
)

// prover asks for the proof of human presence with the providers and the grace
// window of the guard commands. The configuration is read on every proof, with
// the overrides of the managed file, so a change by an administrator counts at
// once. A strong proof opens a window bound to a token that lives in the memory
// of the dashboard session.
type prover struct {
	base    presence.Config
	resolve func() (config.Resolved, error)
	chain   func(presence.Config) presence.Chain
	grace   func(presence.Config) presence.Grace
}

func (p prover) Prove(ctx context.Context, who *uiapi.Actor, action string) error {
	res, rerr := p.resolve()
	cfg := uiapp.EffectivePresence(p.base, res, rerr)
	if !cfg.Required {
		return nil
	}
	grace := p.grace(cfg)
	if who != nil && who.Grace != nil {
		if tok, exp := who.Grace.Get(); tok != "" && grace.Now().Before(exp) {
			if _, ok := grace.Valid(presence.KindToken, presence.TokenBind(tok), cfg.MinStrength.UI, ""); ok {
				return nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout+5*time.Second)
	defer cancel()
	proof, _, err := p.chain(cfg).CheckAuto(ctx, presence.Action{Command: "ui", Text: action}, cfg.MinStrength.UI)
	switch {
	case err == nil:
		openWindow(grace, cfg, who, proof)
		return nil
	case errors.Is(err, presence.ErrDenied):
		return uiapi.Fail(uiapi.CodePresenceDenied, "the system prompt was declined or timed out")
	}
	return uiapi.Fail(uiapi.CodePresenceRequired, "no way to ask you for a proof of presence on this machine")
}

// openWindow starts a window after a strong proof. A failure leaves no window,
// so the next change asks again.
func openWindow(grace presence.Grace, cfg presence.Config, who *uiapi.Actor, proof presence.Proof) {
	if who == nil || who.Grace == nil || proof.Strength != presence.Strong || cfg.Grace.Default <= 0 {
		return
	}
	tok, err := grace.NewToken()
	if err != nil {
		return
	}
	if rec, err := grace.Grant(presence.KindToken, presence.TokenBind(tok), proof.Provider, proof.Strength, cfg.Grace.Default); err == nil && rec.Bind != "" {
		who.Grace.Set(tok, rec.Expires)
	}
}
