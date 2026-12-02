package update

import (
	"context"
	"errors"
)

// RulesDeps are what Rules needs from the outside world. It is a subset of
// Deps: a rules update replaces no binary, so it has no target, no validator and
// no post-install check.
type RulesDeps struct {
	HTTP   HTTPClient
	FS     FS
	Runner Runner
	Finder PathFinder
	Clock  Clock
	Env    func(string) string
	// Verifier replaces the attestation check. Nil builds the GitHub CLI
	// verifier, the same one the binary update uses.
	Verifier Verifier
	// Signature replaces the cosign check of checksums.txt. Nil builds the
	// cosign verifier of the binary update.
	Signature SignatureVerifier
	// StageDir is an existing private directory for the downloads. They are
	// removed again when the call ends.
	StageDir string
	// CurrentVersion is the running binary, only used in the User-Agent.
	CurrentVersion string
}

// Rules downloads the rules bundle of a release. It goes through the same
// release source, the same checksum parsing and the same attestation verifier
// as the binary update, so a bundle is trusted exactly as far as a binary is.
type Rules struct {
	cfg     Config
	deps    RulesDeps
	checker Checker
	updater Updater
}

// complete reports whether every required dependency is set.
func (d RulesDeps) complete() bool {
	return d.HTTP != nil && d.FS != nil && d.Runner != nil && d.Finder != nil && d.Clock != nil && d.StageDir != ""
}

// NewRules builds the downloader from a validated config.
func NewRules(cfg Config, d RulesDeps) (*Rules, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if !d.complete() {
		return nil, errors.New("update: incomplete rules dependencies")
	}
	gh, err := NewGitHub(cfg, d.HTTP, d.Env, d.CurrentVersion)
	if err != nil {
		return nil, err
	}
	if d.Verifier == nil {
		d.Verifier = NewGHVerifier(cfg, d.Finder, d.Runner)
	}
	if d.Signature == nil {
		d.Signature = NewCosignVerifier(cfg, d.Finder, d.Runner)
	}
	return &Rules{
		cfg: cfg, deps: d, checker: Checker{Source: gh, Clock: d.Clock},
		updater: Updater{Cfg: cfg, FS: d.FS, Source: gh, Signature: d.Signature, Verifier: d.Verifier, Clock: d.Clock},
	}, nil
}

// Check finds the release to take rules from: the latest one, or the one named
// by pin. baseline is the version the result is compared with: the installed
// bundle, or the binary when none is installed. An unparsable baseline gives
// RelationUnknown, which callers treat as not newer.
func (r *Rules) Check(ctx context.Context, baseline, pin string) (CheckResult, error) {
	return r.checker.Check(ctx, CheckOptions{Current: baseline, Version: pin})
}

// Fetch downloads the bundle of a release and returns its bytes. The checksums
// file must carry a valid cosign signature and list the bundle, whose SHA-256
// must match; the attestation is checked like for the binary, with no way to
// skip it here. The bundle itself is checked by
// the caller, see policy.ReadBundle.
func (r *Rules) Fetch(ctx context.Context, rel Release) ([]byte, error) {
	plan, err := r.plan(rel)
	if err != nil {
		return nil, err
	}
	st, err := newStage(r.deps.FS, r.updater.Source, r.deps.StageDir, r.cfg.Install.StagePattern)
	if err != nil {
		return nil, err
	}
	defer st.cleanup()
	sums, err := r.updater.fetchChecksums(ctx, st, plan)
	if err != nil {
		return nil, err
	}
	limit := r.cfg.Limits.RulesBytes
	if err := r.updater.fetchArchive(ctx, st, plan, sums, limit); err != nil {
		return nil, err
	}
	// Same chain as the binary: the cosign signature of checksums.txt is proven
	// above and the checksum just now. A gh that runs and rejects the file fails.
	if _, _, err := r.updater.attest(ctx, st.path(plan.Archive.Name), false); err != nil {
		return nil, err
	}
	return readCapped(r.deps.FS, st.path(plan.Archive.Name), limit)
}

// plan names the assets of a release that a rules update needs.
func (r *Rules) plan(rel Release) (Plan, error) {
	name := expand(r.cfg.Assets.RulesName, map[string]string{"project": r.cfg.Assets.Project, "version": rel.Version.String()})
	plan := Plan{Release: rel}
	var err error
	if plan.Archive, err = pick(r.cfg, rel, name); err != nil {
		return Plan{}, err
	}
	if plan.Checksums, err = pick(r.cfg, rel, r.cfg.Assets.ChecksumsName); err != nil {
		return Plan{}, err
	}
	bundle := r.cfg.Assets.ChecksumsName + r.cfg.Signature.BundleSuffix
	if plan.Bundle, err = pick(r.cfg, rel, bundle); err != nil {
		if errors.Is(err, ErrNoAsset) {
			return Plan{}, newErr(ErrSignatureMissing, "error.signature_missing", "name", bundle)
		}
		return Plan{}, err
	}
	return plan, nil
}
