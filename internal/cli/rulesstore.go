package cli

import (
	"errors"
	"time"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/rulestore"
	"github.com/lukassto/zaslon/internal/version"
)

// rulesStore opens the bundle store in the state directory of the config.
func (s shared) rulesStore(c config.Config) (rulestore.Store, error) {
	if c.State.Dir == "" && s.StateDir == nil {
		return rulestore.Store{}, errors.New(s.Msg.Text("cli.rules.no_state_dir"))
	}
	dir, err := s.stateDir(c)
	if err != nil {
		return rulestore.Store{}, err
	}
	return rulestore.At(s.FS, dir, version.Version, s.Now), nil
}

// installedRules loads the installed bundle for an engine. A bundle that does
// not load is not used and the reason becomes a note on every verdict, so the
// built-in rules run and the person sees why.
func (s shared) installedRules(c config.Config) (*policy.Bundle, []string) {
	if s.FS == nil || s.Now == nil {
		return nil, nil
	}
	store, err := s.rulesStore(c)
	if err != nil {
		return nil, nil
	}
	b, _, err := store.Load()
	if err != nil {
		return nil, []string{s.Msg.Text("cli.rules.note_unusable", "detail", err.Error())}
	}
	return b, nil
}

// ageText words how long ago something happened.
func (s shared) ageText(then time.Time) string {
	d := s.Now().Sub(then)
	switch {
	case d >= 48*time.Hour:
		return s.Msg.Text("cli.rules.age_days", "n", itoa(int(d/(24*time.Hour))))
	case d >= time.Hour:
		return s.Msg.Text("cli.rules.age_hours", "n", itoa(int(d/time.Hour)))
	}
	return s.Msg.Text("cli.rules.age_minutes", "n", itoa(int(d/time.Minute)))
}
