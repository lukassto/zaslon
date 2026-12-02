package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
)

// Installer replaces a binary and can undo it.
type Installer struct {
	FS  FS
	Cfg Install
	// GOOS selects the replacement strategy.
	GOOS string
}

// Installed is a completed replacement that can still be rolled back.
type Installed struct {
	fs     FS
	target string
	backup string
}

// Backup returns the path of the old binary.
func (i *Installed) Backup() string { return i.backup }

// Rollback restores the old binary from the backup. On success the backup file
// is consumed by the rename.
func (i *Installed) Rollback() error {
	if err := i.fs.Rename(i.backup, i.target); err != nil {
		return newErr(err, "error.rollback_failed", "backup", i.backup)
	}
	return nil
}

// Replace puts staged in place of target. The staged file must be in the same
// directory, so the final rename is atomic. The old binary stays as a backup.
//
// On systems where a running binary cannot be overwritten (rename_aside_goos)
// the old binary is renamed aside first and the new one renamed in. Elsewhere
// the old binary is copied to the backup and the new one is renamed over the
// target, so the target path never disappears.
func (in Installer) Replace(target, staged string) (*Installed, error) {
	info, err := in.FS.Stat(target)
	if err != nil {
		return nil, newErr(err, "error.install_failed")
	}
	done := &Installed{fs: in.FS, target: target, backup: target + in.Cfg.BackupSuffix}
	if err := in.FS.Chmod(staged, info.Mode().Perm()); err != nil {
		return nil, newErr(err, "error.install_failed")
	}
	if err := in.clearBackup(done.backup); err != nil {
		return nil, err
	}
	replace := func() error { return in.replaceOver(done, staged, info.Mode().Perm()) }
	if slices.Contains(in.Cfg.RenameAsideGOOS, in.GOOS) {
		replace = func() error { return in.replaceAside(done, staged) }
	}
	if err := replace(); err != nil {
		return nil, err
	}
	return done, nil
}

func (in Installer) clearBackup(backup string) error {
	if err := in.FS.Remove(backup); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return newErr(err, "error.install_failed")
	}
	return nil
}

func (in Installer) replaceAside(d *Installed, staged string) error {
	if err := in.FS.Rename(d.target, d.backup); err != nil {
		return newErr(err, "error.install_failed")
	}
	if err := in.FS.Rename(staged, d.target); err != nil {
		if rerr := d.Rollback(); rerr != nil {
			return errors.Join(newErr(err, "error.install_failed"), rerr)
		}
		return newErr(err, "error.install_failed")
	}
	return nil
}

func (in Installer) replaceOver(d *Installed, staged string, perm fs.FileMode) error {
	if err := in.copyFile(d.target, d.backup, perm); err != nil {
		_ = in.FS.Remove(d.backup)
		return newErr(err, "error.install_failed")
	}
	if err := in.FS.Rename(staged, d.target); err != nil {
		_ = in.FS.Remove(d.backup)
		return newErr(err, "error.install_failed")
	}
	return nil
}

func (in Installer) copyFile(src, dst string, perm fs.FileMode) (err error) {
	r, err := in.FS.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	w, err := in.FS.Create(dst, perm)
	if err != nil {
		return err
	}
	if _, err = io.Copy(w, r); err != nil {
		_ = w.Close()
		return fmt.Errorf("copy backup: %w", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("close backup: %w", err)
	}
	return nil
}
