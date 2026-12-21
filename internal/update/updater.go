package update

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
)

// Updater downloads, verifies and installs one planned release. It holds no
// state between calls and reaches the outside world only through its fields.
type Updater struct {
	Cfg       Config
	FS        FS
	Source    Downloader
	Signature SignatureVerifier
	Verifier  Verifier
	Validator BinaryValidator
	Version   VersionChecker
	Clock     Clock
	// Doctor runs the post-install check. It does nothing when disabled.
	Doctor PostChecker
	// GOOS selects the replacement strategy of the Installer.
	GOOS string

	// rep is the Reporter of the running Apply, set from ApplyOptions.
	rep Reporter
}

// ApplyOptions are the per-run choices.
type ApplyOptions struct {
	// Target is the binary to replace.
	Target string
	// ProjectDir is refused as a location of Target. May be empty.
	ProjectDir string
	// SkipAttestation skips only the GitHub attestation. The signature and the checksum are never skipped.
	SkipAttestation bool
	// Report hears about the progress. It may be nil.
	Report Reporter
}

// Result describes a finished update.
type Result struct {
	Target  string
	Backup  string
	Version Version
	// Checks tells which checks passed, also when the update failed later.
	Checks Checks
	// Post is what the check of the new binary found.
	Post PostResult
}

// Preflight resolves symbolic links of target and checks that the binary may
// be replaced. It does not touch the network. Dry runs call it too.
func (u Updater) Preflight(target, projectDir string) (string, error) {
	resolved, err := u.FS.EvalSymlinks(target)
	if err != nil {
		return "", newErr(ErrTargetUnsafe, "error.target_unsafe", "detail", err.Error())
	}
	if err := u.Validator.Validate(resolved, projectDir); err != nil {
		return "", err
	}
	return resolved, nil
}

// Apply installs the planned release over opts.Target. On any failure after the
// binary was replaced, the old binary is put back.
func (u Updater) Apply(ctx context.Context, plan Plan, opts ApplyOptions) (Result, error) {
	u.rep = opts.Report
	target, err := u.Preflight(opts.Target, opts.ProjectDir)
	if err != nil {
		return Result{}, err
	}
	st, err := newStage(u.FS, u.Source, filepath.Dir(target), u.Cfg.Install.StagePattern)
	if err != nil {
		return Result{}, err
	}
	defer st.cleanup()
	unlock, err := locker{fs: u.FS, clock: u.Clock, stale: u.Cfg.Install.LockStale}.
		acquire(target + u.Cfg.Install.LockSuffix)
	if err != nil {
		return Result{}, err
	}
	defer unlock()

	res := Result{Target: target, Version: plan.Release.Version}
	staged, err := u.prepare(ctx, st, plan, opts.SkipAttestation, &res.Checks)
	if err != nil {
		return res, err
	}
	res.Backup, res.Post, err = u.install(ctx, target, staged, plan.Release.Version)
	return res, err
}

// install replaces the target and verifies the installed file, rolling back
// when that check fails or when the new binary's doctor reports a failure that
// the old binary's doctor did not.
func (u Updater) install(ctx context.Context, target, staged string, want Version) (string, PostResult, error) {
	var before DoctorRun
	if u.Doctor.Cfg.Enabled {
		before = u.Doctor.Probe(ctx, target)
	}
	inst := Installer{FS: u.FS, Cfg: u.Cfg.Install, GOOS: u.GOOS}
	done, err := inst.Replace(target, staged)
	if err != nil {
		return "", PostResult{}, err
	}
	if err := u.Version.Check(ctx, target, want); err != nil {
		return u.undo(done, err)
	}
	if !u.Doctor.Cfg.Enabled {
		return done.Backup(), PostResult{}, nil
	}
	after := u.Doctor.Probe(ctx, target)
	if why := u.Doctor.Regression(before, after); len(why) > 0 {
		return u.undo(done, newErr(ErrPostCheck, "error.post_check_failed", "detail", strings.Join(why, ", ")))
	}
	post := PostResult{Ran: true, Warned: after.Warned}
	if u.Doctor.failing(after) {
		post.Inherited = after.Failed
		if len(post.Inherited) == 0 {
			post.Inherited = []string{"doctor exit code " + strconv.Itoa(after.Exit)}
		}
	}
	return done.Backup(), post, nil
}

// undo restores the old binary and returns the reason, joined with the restore
// error when that failed too.
func (u Updater) undo(done *Installed, reason error) (string, PostResult, error) {
	if rerr := done.Rollback(); rerr != nil {
		return done.Backup(), PostResult{}, errors.Join(reason, rerr)
	}
	return "", PostResult{}, reason
}
