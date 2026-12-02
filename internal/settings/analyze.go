package settings

import (
	"path/filepath"
	"slices"
	"strings"
)

// Severity of a finding.
type Severity string

// Finding severities.
const (
	SevInfo Severity = "info"
	SevWarn Severity = "warn"
	SevFail Severity = "fail"
)

// Finding codes. They let a consumer sort findings without reading text.
const (
	CodeUnreadable      = "unreadable"
	CodeInvalid         = "invalid"
	CodeManagedDisable  = "managed-disable-all-hooks"
	CodeManagedOnly     = "managed-only"
	CodeManagedOnlyOK   = "managed-only-covered"
	CodeDisableAllHooks = "disable-all-hooks"
	CodeManagedForeign  = "managed-foreign-hook"
)

// Finding is one thing the analysis noticed.
type Finding struct {
	Severity Severity
	Scope    Scope
	Path     string
	Message  string
	// Code names the kind of finding, see the Code constants.
	Code string
}

// Registration is one Zaslon hook that the host will run.
type Registration struct {
	Scope     Scope
	Path      string
	Event     string // PreToolUse or PostToolUse
	Binary    string
	OnFailure string
	Matcher   string
	// Arg is the hook subcommand ("pre" or "post") and Command and Args are
	// the command exactly as registered, in shell or exec form.
	Arg     string
	Command string
	Args    []string
}

// Analysis is the effective hook state across all settings sources.
type Analysis struct {
	// Active are the Zaslon hooks that the host runs.
	Active []Registration
	// Inactive are Zaslon hooks that exist in a file but are switched off,
	// with the reason in Findings.
	Inactive []Registration
	Findings []Finding
	// ManagedOpaque is true when managed settings may also come from an MDM
	// profile or the claude.ai console, which a file reader cannot see.
	ManagedOpaque bool
}

type parsed struct {
	src Source
	sum Summary
}

// switches are the hook switches found across all documents.
type switches struct {
	managedOnly       bool
	disabledManaged   bool
	disableNonManaged *bool
	disableSource     Source
}

func (s switches) nonManagedOff() bool { return s.disableNonManaged != nil && *s.disableNonManaged }

// Analyze works out which Zaslon hooks the host runs, given all settings
// files. It models the documented rules: hook lists of all scopes are added
// together, a non-managed disableAllHooks switches off non-managed hooks only,
// a managed disableAllHooks switches off everything, and allowManagedHooksOnly
// in managed settings blocks the hooks of every other scope. For
// disableAllHooks the value of the highest-precedence scope that sets it wins
// (managed, then local, project, user).
func (c *Config) Analyze(sources []Source) Analysis {
	a := Analysis{ManagedOpaque: true}
	docs := c.readDocs(sources, &a)
	sw := findSwitches(docs)
	c.classify(docs, sw, &a)
	c.switchFindings(sw, &a)
	c.foreignManaged(docs, &a)
	return a
}

// readDocs inspects every source. A source that cannot be read or parsed
// becomes a warning, and the host ignores it.
func (c *Config) readDocs(sources []Source, a *Analysis) []parsed {
	var docs []parsed
	for _, src := range sources {
		switch {
		case src.Err != nil:
			a.Findings = append(a.Findings, Finding{
				Severity: SevWarn, Scope: src.Scope, Path: src.Path, Code: CodeUnreadable,
				Message: c.Text("finding.unreadable", "error", src.Err.Error()),
			})
		case src.Exists():
			sum, err := c.Inspect(src.Data)
			if err != nil {
				a.Findings = append(a.Findings, Finding{
					Severity: SevWarn, Scope: src.Scope, Path: src.Path, Code: CodeInvalid,
					Message: c.Text("finding.invalid", "error", err.Error()),
				})
				continue
			}
			docs = append(docs, parsed{src, sum})
		}
	}
	return docs
}

func findSwitches(docs []parsed) switches {
	var sw switches
	for _, d := range docs {
		if d.src.Scope == ScopeManaged {
			if d.sum.AllowManagedHooksOnly != nil && *d.sum.AllowManagedHooksOnly {
				sw.managedOnly = true
			}
			if d.sum.DisableAllHooks != nil {
				sw.disabledManaged = *d.sum.DisableAllHooks
			}
			continue
		}
		// Sources are in precedence order user, project, local, so a later
		// document overrides an earlier one.
		if d.sum.DisableAllHooks != nil {
			sw.disableNonManaged, sw.disableSource = d.sum.DisableAllHooks, d.src
		}
	}
	return sw
}

// classify sorts the Zaslon hooks into active and inactive.
func (c *Config) classify(docs []parsed, sw switches, a *Analysis) {
	for _, d := range docs {
		for _, h := range d.sum.Hooks {
			if !h.Own {
				continue
			}
			reg := Registration{
				Scope: d.src.Scope, Path: d.src.Path, Event: h.Event, Binary: h.Binary, OnFailure: h.OnFailure,
				Matcher: h.Matcher, Arg: h.Arg, Command: h.Command, Args: h.Args,
			}
			nonManaged := d.src.Scope != ScopeManaged
			if sw.disabledManaged || nonManaged && (sw.managedOnly || sw.nonManagedOff()) {
				a.Inactive = append(a.Inactive, reg)
			} else {
				a.Active = append(a.Active, reg)
			}
		}
	}
}

// managedWhere lists the managed files that carry active Zaslon hooks.
func managedWhere(a *Analysis) []string {
	var where []string
	for _, r := range a.Active {
		if r.Scope == ScopeManaged && !slices.Contains(where, r.Path) {
			where = append(where, r.Path)
		}
	}
	return where
}

// missingManagedEvents lists the events for which no active managed Zaslon
// hook exists.
func (c *Config) missingManagedEvents(a *Analysis) []string {
	var missing []string
	for _, ev := range c.Hook.Events {
		if ev.Observer {
			continue
		}
		covered := slices.ContainsFunc(a.Active, func(r Registration) bool {
			return r.Scope == ScopeManaged && r.Event == ev.Event
		})
		if !covered {
			missing = append(missing, ev.Event)
		}
	}
	return missing
}

func (c *Config) switchFindings(sw switches, a *Analysis) {
	if sw.disabledManaged {
		a.Findings = append(a.Findings, Finding{
			Severity: SevFail, Scope: ScopeManaged, Code: CodeManagedDisable, Message: c.Text("finding.managed_disable"),
		})
	}
	if sw.managedOnly {
		a.Findings = append(a.Findings, c.managedOnlyFinding(a))
	}
	if sw.nonManagedOff() {
		managed := c.Text("finding.managed_none")
		if where := managedWhere(a); len(where) > 0 {
			managed = c.Text("finding.managed_still_runs", "where", strings.Join(where, ", "))
		}
		a.Findings = append(a.Findings, Finding{
			Severity: SevFail, Scope: sw.disableSource.Scope, Path: sw.disableSource.Path, Code: CodeDisableAllHooks,
			Message: c.Text("finding.disable_user", "managed", managed),
		})
	}
}

// managedOnlyFinding says what allowManagedHooksOnly means for Zaslon: a
// failure unless the managed settings carry Zaslon's hooks themselves.
func (c *Config) managedOnlyFinding(a *Analysis) Finding {
	f := Finding{Severity: SevFail, Scope: ScopeManaged, Code: CodeManagedOnly}
	where := strings.Join(managedWhere(a), ", ")
	missing := c.missingManagedEvents(a)
	switch {
	case len(missing) == 0:
		f.Severity, f.Code = SevInfo, CodeManagedOnlyOK
		f.Message = c.Text("finding.managed_only_ok", "where", where)
	case where == "":
		f.Message = c.Text("finding.managed_only")
	default:
		f.Message = c.Text("finding.managed_only_partial", "events", strings.Join(missing, ", "), "where", where)
	}
	return f
}

// foreignManaged notes a managed hook of another tool, once per file.
func (c *Config) foreignManaged(docs []parsed, a *Analysis) {
	for _, d := range docs {
		if d.src.Scope != ScopeManaged {
			continue
		}
		for _, h := range d.sum.Hooks {
			if !h.Own {
				a.Findings = append(a.Findings, Finding{
					Severity: SevInfo, Scope: ScopeManaged, Path: d.src.Path, Code: CodeManagedForeign,
					Message: c.Text("finding.managed_foreign", "event", h.Event),
				})
				break
			}
		}
	}
}

// ActiveFor returns the active registrations of one event.
func (a Analysis) ActiveFor(event string) []Registration {
	var out []Registration
	for _, r := range a.Active {
		if r.Event == event {
			out = append(out, r)
		}
	}
	return out
}

// BinaryInside reports whether path is inside dir (both absolute and clean).
func BinaryInside(path, dir string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
