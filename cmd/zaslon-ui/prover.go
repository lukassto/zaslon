package main

import (
	"context"
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// prover asks for the proof of human presence with the providers and the grace
// window of the guard commands. A strong proof opens a window bound to a token
// that lives in the memory of the dashboard session.
type prover struct {
	cfg   presence.Config
	chain presence.Chain
	grace presence.Grace
}

func (p prover) Prove(ctx context.Context, who *uiapi.Actor, action string) error {
	if !p.cfg.Required {
		return nil
	}
	if who != nil && who.Grace != nil {
		if tok, exp := who.Grace.Get(); tok != "" && p.grace.Now().Before(exp) {
			if _, ok := p.grace.Valid(presence.KindToken, presence.TokenBind(tok), p.cfg.MinStrength.UI, ""); ok {
				return nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, p.cfg.Timeout+5*time.Second)
	defer cancel()
	proof, _, err := p.chain.CheckAuto(ctx, presence.Action{Command: "ui", Text: action}, p.cfg.MinStrength.UI)
	switch {
	case err == nil:
		p.open(who, proof)
		return nil
	case errors.Is(err, presence.ErrDenied):
		return uiapi.Fail(uiapi.CodePresenceDenied, "the system prompt was declined or timed out")
	}
	return uiapi.Fail(uiapi.CodePresenceRequired, "no way to ask you for a proof of presence on this machine")
}

// open starts a window after a strong proof. A failure leaves no window, so the
// next change asks again.
func (p prover) open(who *uiapi.Actor, proof presence.Proof) {
	if who == nil || who.Grace == nil || proof.Strength != presence.Strong || p.cfg.Grace.Default <= 0 {
		return
	}
	tok, err := p.grace.NewToken()
	if err != nil {
		return
	}
	if rec, err := p.grace.Grant(presence.KindToken, presence.TokenBind(tok), proof.Provider, proof.Strength, p.cfg.Grace.Default); err == nil && rec.Bind != "" {
		who.Grace.Set(tok, rec.Expires)
	}
}
