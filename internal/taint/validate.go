package taint

import (
	"io/fs"
	"slices"
	"strings"
)

// Validate checks every value of c. Constructors call it, so a Store never
// runs with a limit of zero or a rule that cannot match.
func (c Config) Validate() error {
	for _, check := range []func() error{c.checkLimits, c.checkFiles, c.checkLocks, c.checkList, c.checkPaths, c.checkClassify, c.checkDecay} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) checkLimits() error {
	l := c.Limits
	for _, f := range []struct {
		name string
		v    int64
	}{{"max_sources", int64(l.MaxSources)}, {"max_kind", int64(l.MaxKind)}, {"max_ref", int64(l.MaxRef)}, {"max_file_bytes", l.MaxFileSize}, {"max_sidecar_bytes", l.MaxSidecar}, {"max_trusted_use_bytes", l.MaxTrustedUse}, {"trusted_use_gap", int64(l.TrustedUseGap)}, {"last_mark_gap", int64(l.LastMarkGap)}} {
		if f.v <= 0 {
			return fail("cfg_limit", "name", f.name)
		}
	}
	return nil
}

func (c Config) checkFiles() error {
	f := c.Files
	for _, n := range []struct{ name, v string }{{"lock_name", f.LockName}, {"tmp_prefix", f.TmpPrefix}, {"session_suffix", f.SessionSuffix}, {"trusted_use_name", f.TrustedUseName}} {
		if n.v == "" || strings.ContainsAny(n.v, `/\`) {
			return fail("cfg_file", "name", n.name)
		}
	}
	if err := c.checkSidecars(); err != nil {
		return err
	}
	for _, m := range []struct {
		name string
		v    fs.FileMode
	}{{"dir_mode", f.DirMode}, {"lock_mode", f.LockMode}} {
		if m.v == 0 || m.v&^fs.ModePerm != 0 {
			return fail("cfg_mode", "name", m.name)
		}
	}
	return nil
}

func (c Config) checkLocks() error {
	l := c.Locks
	for _, d := range []struct {
		name string
		v    int64
	}{{"wait", int64(l.Wait)}, {"backoff_start", int64(l.BackoffStart)}, {"backoff_max", int64(l.BackoffMax)}, {"stale_after", int64(l.StaleAfter)}, {"poll", int64(l.Poll)}} {
		if d.v <= 0 {
			return fail("cfg_lock", "name", d.name)
		}
	}
	return nil
}

func (c Config) checkPaths() error {
	p := c.Paths
	for _, s := range []struct {
		name string
		v    string
	}{{"override_env", p.OverrideEnv}, {"xdg_env", p.XDGEnv}, {"xdg_dir", p.XDGDir}, {"windows_env", p.WindowsEnv}, {"home_env", p.HomeEnv}, {"home_env_windows", p.HomeEnvWindows}} {
		if s.v == "" {
			return fail("cfg_path", "name", s.name)
		}
	}
	for _, l := range []struct {
		name string
		v    []string
	}{{"windows_dir", p.WindowsDir}, {"darwin_dir", p.DarwinDir}, {"default_dir", p.DefaultDir}} {
		if len(l.v) == 0 {
			return fail("cfg_path", "name", l.name)
		}
	}
	return nil
}

func (c Config) checkClassify() error {
	for i, r := range c.Classify.Tools {
		if !validRule(r) {
			return fail("cfg_rule", "index", itoa(i+1))
		}
		if len(r.Kind) > c.Limits.MaxKind {
			return fail("cfg_kind_len", "name", r.Kind)
		}
	}
	rd := c.Classify.Read
	if t, ok := ParseTier(rd.Tier); rd.Kind == "" || rd.Ref == "" || !ok || t == TierTrusted {
		return fail("cfg_read")
	}
	return c.checkBash()
}

func (c Config) checkBash() error {
	b := c.Classify.Bash
	if t, ok := ParseTier(b.LocalTier); !ok || t == TierTrusted || len(b.LocalHosts) == 0 {
		return fail("cfg_bash_local")
	}
	for i, r := range b.Rules {
		if !validBashRule(r) {
			return fail("cfg_bash_rule", "index", itoa(i+1))
		}
		if len(r.Kind) > c.Limits.MaxKind {
			return fail("cfg_kind_len", "name", r.Kind)
		}
	}
	return nil
}

func validBashRule(r BashRule) bool {
	t, ok := ParseTier(r.Tier)
	refOK := r.Ref == refHost || r.Ref == refCommand
	return ok && t != TierTrusted && r.Kind != "" && refOK && len(r.Commands) > 0 && !slices.Contains(r.Commands, "")
}

func validRule(r ToolRule) bool {
	t, ok := ParseTier(r.Tier)
	return r.Kind != "" && ok && t != TierTrusted && (len(r.Names) > 0 || r.Prefix != "")
}

func (c Config) checkSidecars() error {
	for _, suffix := range c.Files.SidecarSuffixes {
		if suffix == "" || suffix == c.Files.SessionSuffix || strings.ContainsAny(suffix, `/\`) {
			return fail("cfg_file", "name", "sidecar_suffixes")
		}
	}
	return nil
}

func (c Config) checkDecay() error {
	if c.Decay.After < 0 {
		return fail("cfg_decay")
	}
	for _, k := range c.Decay.NeverKinds {
		if k == "" || len(k) > c.Limits.MaxKind {
			return fail("cfg_decay_kind", "name", k)
		}
	}
	return nil
}

func (c Config) checkList() error {
	l := c.List
	if l.RecentWindow <= 0 || l.BlockedWindow <= 0 || l.SecretKind == "" || l.MinPrefix <= 0 || l.MinPrefix > len(SessionID("")) {
		return fail("cfg_list")
	}
	return nil
}
