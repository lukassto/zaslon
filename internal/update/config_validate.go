package update

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Validate checks that a Config is complete and safe to use. It is strict on
// purpose: an update tool that guesses is an attack surface.
func (c Config) Validate() error {
	return errors.Join(
		c.validateNetwork(),
		c.validateLimits(),
		c.validateAssets(),
		c.validateCommands(),
		c.PostInstall.validate(),
		c.Notes.validate(),
	)
}

func (c Config) validateNetwork() error {
	var errs []error
	if !validRepository(c.Repository) {
		errs = append(errs, fmt.Errorf("repository %q is not owner/name", c.Repository))
	}
	errs = append(errs, c.validateAPIURL(), c.validateHosts())
	for name, v := range map[string]string{
		"latest_path": c.LatestPath, "tag_path": c.TagPath, "accept": c.Accept, "user_agent": c.UserAgent,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is empty", name))
		}
	}
	return errors.Join(errs...)
}

func (c Config) validateAPIURL() error {
	u, err := url.Parse(c.APIBaseURL)
	switch {
	case err != nil || u.Scheme != schemeHTTPS || u.Hostname() == "" || u.User != nil:
		return fmt.Errorf("api_base_url %q must be an https URL without user info", c.APIBaseURL)
	case !hostAllowed(c.AllowedHosts, u.Hostname()):
		return fmt.Errorf("api_base_url host %q is not in allowed_hosts", u.Hostname())
	}
	return nil
}

func (c Config) validateHosts() error {
	if len(c.AllowedHosts) == 0 {
		return errors.New("allowed_hosts is empty")
	}
	var errs []error
	for _, h := range c.AllowedHosts {
		if h == "" || strings.ContainsAny(h, "/:@ ") {
			errs = append(errs, fmt.Errorf("allowed_hosts entry %q is not a bare host name", h))
		}
	}
	return errors.Join(errs...)
}

func (c Config) validateLimits() error {
	l, t := c.Limits, c.Timeouts
	var errs []error
	for name, v := range map[string]int64{
		"limits.api_bytes": l.APIBytes, "limits.checksums_bytes": l.ChecksumsBytes,
		"limits.archive_bytes": l.ArchiveBytes, "limits.rules_bytes": l.RulesBytes, "limits.binary_bytes": l.BinaryBytes,
		"limits.archive_entries": int64(l.ArchiveEntries), "limits.notes_bytes": int64(l.NotesBytes),
		"limits.command_output_bytes": l.CommandOutputBytes, "limits.max_redirects": int64(l.MaxRedirects),
		"timeouts.request": int64(t.Request), "timeouts.download": int64(t.Download),
		"timeouts.signature": int64(t.Signature), "timeouts.attestation": int64(t.Attestation), "timeouts.version_check": int64(t.VersionCheck),
		"install.lock_stale": int64(c.Install.LockStale),
	} {
		if v <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive", name))
		}
	}
	return errors.Join(errs...)
}

func (c Config) validateAssets() error {
	a := c.Assets
	var errs []error
	for _, want := range []string{"{version}", "{os}", "{arch}"} {
		if !strings.Contains(a.ArchiveName, want) {
			errs = append(errs, fmt.Errorf("assets.archive_name must contain %s", want))
		}
	}
	if !strings.Contains(a.RulesName, "{version}") {
		errs = append(errs, errors.New("assets.rules_name must contain {version}"))
	}
	for name, v := range map[string]string{
		"assets.project": a.Project, "assets.checksums_name": a.ChecksumsName, "assets.binary_name": a.BinaryName,
	} {
		if !plainName(v) {
			errs = append(errs, fmt.Errorf("assets.%s %q is not a plain file name", name, v))
		}
	}
	return errors.Join(append(errs, a.validateFormats(), validatePlatforms(c.Platforms))...)
}

func (a Assets) validateFormats() error {
	var errs []error
	for goos, f := range a.ArchiveFormats {
		if f != formatTarGz && f != formatZip {
			errs = append(errs, fmt.Errorf("assets.archive_formats[%s] %q is not tar.gz or zip", goos, f))
		}
	}
	if _, ok := a.ArchiveFormats[defaultKey]; !ok {
		errs = append(errs, errors.New("assets.archive_formats needs a default entry"))
	}
	return errors.Join(errs...)
}

func validatePlatforms(platforms []string) error {
	var errs []error
	for _, p := range platforms {
		if goos, arch, ok := strings.Cut(p, "/"); !ok || goos == "" || arch == "" {
			errs = append(errs, fmt.Errorf("platform %q is not goos/goarch", p))
		}
	}
	return errors.Join(errs...)
}

func (c Config) validateCommands() error {
	return errors.Join(c.validateAttestation(), c.validateSignature(), c.validateInstallTools())
}

func (c Config) validateAttestation() error {
	if c.Attestation.Command == "" || len(c.Attestation.Args) == 0 || len(c.Attestation.AuthArgs) == 0 {
		return errors.New("attestation needs a command, args and auth_args")
	}
	return nil
}

func (c Config) validateSignature() error {
	sg := c.Signature
	if sg.Command == "" || len(sg.Args) == 0 || len(sg.VersionArgs) == 0 || sg.MinMajor < 1 ||
		sg.Identity == "" || sg.Issuer == "" || sg.BundleSuffix == "" {
		return errors.New("signature needs command, args, version_args, min_major, identity, issuer and bundle_suffix")
	}
	return nil
}

func (c Config) validateInstallTools() error {
	var errs []error
	if len(c.VersionCheck.Args) == 0 {
		errs = append(errs, errors.New("version_check.args is empty"))
	}
	if c.Install.BackupSuffix == "" || c.Install.LockSuffix == "" || !strings.Contains(c.Install.StagePattern, "*") {
		errs = append(errs, errors.New("install needs backup_suffix, lock_suffix and a stage_pattern with *"))
	}
	if len(c.Confirm.YesAnswers) == 0 {
		errs = append(errs, errors.New("confirm.yes_answers is empty"))
	}
	return errors.Join(errs...)
}

func validRepository(r string) bool {
	owner, name, ok := strings.Cut(r, "/")
	return ok && plainName(owner) && plainName(name) && !strings.Contains(name, "/")
}

// plainName accepts letters, digits, dot, dash and underscore, so a value can
// be put into a path or a file name without escaping.
func plainName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		if !plainRune(r) {
			return false
		}
	}
	return true
}

func plainRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_'
}

// validate checks the post-install settings. A disabled check needs no data.
func (p PostInstall) validate() error {
	if !p.Enabled {
		return nil
	}
	var errs []error
	if len(p.Args) == 0 {
		errs = append(errs, errors.New("post_install.args is empty"))
	}
	if p.Timeout <= 0 {
		errs = append(errs, errors.New("post_install.timeout must be positive"))
	}
	if p.FailureExit <= 0 || p.WarningExit < 0 || p.FailureExit == p.WarningExit {
		errs = append(errs, errors.New("post_install needs a positive failure_exit_code that differs from warning_exit_code"))
	}
	return errors.Join(errs...)
}
