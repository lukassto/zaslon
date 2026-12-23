package config

import (
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Limits that protect the guard from absurd settings. They bound a tunable, they
// are not tunables themselves.
const (
	// MaxHookInput is the largest hook input the hook adapter accepts, see
	// hook.MaxInputBytes. A bigger setting would silently do nothing.
	MaxHookInput = 8 << 20
	maxScanBytes = 64 << 20
	// Upper bounds of the blast measurement. They keep a typo from turning a
	// bounded look into a long walk.
	maxBlastEntries  = 1_000_000
	maxBlastDepth    = 4096
	maxBlastGitBytes = 64 << 20
	maxBlastGitCap   = 1_000_000
	maxRetention     = 3650
	maxHostTime      = 600
	// maxRepeatNotice bounds ask.repeat_notice_after.
	maxRepeatNotice = 10_000
)

var (
	versionRe  = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	toolNameRe = regexp.MustCompile(`^[A-Za-z0-9_*]+$`)
	envNameRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	ruleRe     = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_*-]+)*$`)
	cmdNameRe  = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

// checker validates the rendered value of one key. It returns nil, never a
// typed nil, when the value is fine.
type checker func(k Key, v string) error

// validators maps a key to its check. Keys that accept any value of their
// kind (booleans, free flags) have none. It is a function, not a package
// variable, so no state is shared.
func validators() map[string]checker {
	return map[string]checker{
		"preset":                    oneOf("strict", "balanced", "guardrails"),
		"mode":                      oneOf("enforce", "monitor"),
		"monitor_rules":             optionalItems(ruleRe, "rule ids or packs such as git.*"),
		"policy.user_file":          absOrEmpty,
		"policy.project_file":       relative,
		"policy.dirs":               absItems,
		"policy.ancestor_ceiling":   absOrEmpty,
		"policy.trusted_trees":      absItems,
		"shell.wrappers_file":       absOrEmpty,
		"hook.timeout":              duration(10*time.Millisecond, 10*time.Minute),
		"hook.max_input_bytes":      intRange(1024, MaxHookInput),
		"hook.command_view":         oneOf("summary", "full", "off"),
		"hook.summary_max_chars":    intRange(40, 1000),
		"host.matcher":              matcher,
		"host.timeout_seconds":      intRange(1, maxHostTime),
		"state.dir":                 absOrEmpty,
		"audit.file":                absOrEmpty,
		"audit.retention_days":      intRange(1, maxRetention),
		"notify.on":                 optionalItemsOf("ask", "deny", "redaction"),
		"notify.command":            absOrEmpty,
		"notify.timeout":            duration(100*time.Millisecond, 10*time.Second),
		"update.url":                httpsURL,
		"update.timeout":            duration(500*time.Millisecond, time.Minute),
		"doctor.min_claude_version": pattern(versionRe, "x.y.z"),
		"doctor.version_timeout":    duration(100*time.Millisecond, time.Minute),
		"doctor.claude_command":     pattern(cmdNameRe, "a command name or path"),
		"doctor.required_tools":     eachItem(toolNameRe, "letters, digits, _ and *"),
		"agent.env_vars":            eachItem(envNameRe, "environment variable names"),
		"scan.max_bytes":            intRange(1, maxScanBytes),
		"redirect.rules":            optionalItems(ruleRe, "rule ids or packs such as git.*"),
		"redirect.trash_dir":        subdir,
		"taint.denied_path_window":  duration(time.Minute, 24*time.Hour),
		"taint.held_call_window":    duration(time.Minute, 24*time.Hour),
		"taint.release_window":      duration(10*time.Second, time.Hour),
		"taint.decay":               zeroOr(duration(5*time.Minute, 24*time.Hour)),
		"ask.repeat_notice_after":   zeroOr(intRange(1, maxRepeatNotice)),
		"blast.budget":              duration(time.Millisecond, time.Second),
		"blast.max_entries":         intRange(1, maxBlastEntries),
		"blast.max_depth":           intRange(1, maxBlastDepth),
		"blast.max_git_bytes":       intRange(1024, maxBlastGitBytes),
		"blast.git_cap":             intRange(1, maxBlastGitCap),
	}
}

func oneOf(allowed ...string) checker {
	return func(k Key, v string) error {
		for _, a := range allowed {
			if v == a {
				return nil
			}
		}
		return k.err(CodeBadValue, v, strings.Join(allowed, ", "))
	}
}

func duration(lo, hi time.Duration) checker {
	return func(k Key, v string) error {
		d, err := time.ParseDuration(v)
		if err != nil || d < lo || d > hi {
			return k.err(CodeOutOfRange, v, lo.String()+" to "+hi.String())
		}
		return nil
	}
}

// zeroOr accepts 0 as well as what check accepts.
func zeroOr(check checker) checker {
	return func(k Key, v string) error {
		if v == "0" {
			return nil
		}
		return check(k, v)
	}
}

func intRange(lo, hi int) checker {
	return func(k Key, v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			return k.err(CodeOutOfRange, v, strconv.Itoa(lo)+" to "+strconv.Itoa(hi))
		}
		return nil
	}
}

// matchAll is the host matcher that runs a hook for every tool. As a regular
// expression it would not compile, so it is accepted by name.
const matchAll = "*"

func matcher(k Key, v string) error {
	if _, err := regexp.Compile(v); v != matchAll && (err != nil || v == "") {
		return k.err(CodeBadRegexp, v, "")
	}
	return nil
}

func absOrEmpty(k Key, v string) error {
	if v != "" && !filepath.IsAbs(v) {
		return k.err(CodeNotAbs, v, "")
	}
	return nil
}

// absItems accepts a list, possibly empty, of absolute paths.
func absItems(k Key, v string) error {
	for _, it := range splitList(v) {
		if !filepath.IsAbs(it) {
			return k.err(CodeNotAbs, it, "")
		}
	}
	return nil
}

func httpsURL(k Key, v string) error {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return k.err(CodeBadURL, v, "https://host/path")
	}
	return nil
}

func pattern(re *regexp.Regexp, want string) checker {
	return func(k Key, v string) error {
		if !re.MatchString(v) {
			return k.err(CodeBadValue, v, want)
		}
		return nil
	}
}

// eachItem checks a comma separated list: it must not be empty and every
// item must match re.
func eachItem(re *regexp.Regexp, want string) checker {
	return func(k Key, v string) error {
		items := splitList(v)
		if len(items) == 0 {
			return k.err(CodeEmptyList, v, want)
		}
		for _, it := range items {
			if !re.MatchString(it) {
				return k.err(CodeBadName, it, want)
			}
		}
		return nil
	}
}

func relative(k Key, v string) error {
	if v == "" || filepath.IsAbs(v) {
		return k.err(CodeBadValue, v, "a path relative to the project directory")
	}
	return nil
}

// subdir accepts a relative path that stays below its base: no "..", no
// "." and no separator at the start.
func subdir(k Key, v string) error {
	clean := filepath.Clean(v)
	if err := relative(k, v); err != nil {
		return err
	}
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || clean != strings.TrimSuffix(v, "/") {
		return k.err(CodeBadValue, v, "a clean path below the project directory")
	}
	return nil
}

// optionalItems is eachItem for a list that may be empty.
func optionalItems(re *regexp.Regexp, want string) checker {
	each := eachItem(re, want)
	return func(k Key, v string) error {
		if len(splitList(v)) == 0 {
			return nil
		}
		return each(k, v)
	}
}

// optionalItemsOf accepts a list, possibly empty, whose every item is one of
// the allowed names.
func optionalItemsOf(allowed ...string) checker {
	return func(k Key, v string) error {
		for _, it := range splitList(v) {
			if !slices.Contains(allowed, it) {
				return k.err(CodeBadName, it, strings.Join(allowed, ", "))
			}
		}
		return nil
	}
}
