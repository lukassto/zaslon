package policy

import (
	"fmt"
	"path"
	"strings"
)

// Content analysis reads what a call writes into a file whose text steers
// tools later: the scripts of a package manifest, the registry of a package
// manager. The engine finds the new text in the input of Write, Edit and
// MultiEdit and in static shell writes (echo, printf, a heredoc, tee), runs the
// analyser of the file's format on it, and hands the findings to the rule that
// owns the check. Scripts found in the text go through the shell engine as
// units of their own, so a deny there is a deny.

// Finding classes. The sentence of each class is in the content details.
const (
	classUnparseable   = "unparseable"
	classOversize      = "oversize"
	classLifecycle     = "lifecycle"
	classInsecure      = "insecure"
	classRawIP         = "raw_ip"
	classTempDir       = "temp"
	classUnknownHost   = "unknown_host"
	classExec          = "exec"
	classPRTarget      = "pr_target"
	classRemoved       = "removed"
	classExempted      = "exempted"
	classTLSOff        = "tls_off"
	classDepSource     = "dep_source"
	classHostAccess    = "host_access"
	classAllowlisted   = "allowlisted"
	classSourceSwap    = "source_swap"
	classFloatingRev   = "floating_rev"
	classSecretOut     = "secret_exposure"
	checkLifecycle     = "lifecycle_script"
	checkRegistryFile  = "registry_file"
	checkBuildScript   = "build_script"
	checkWorkflow      = "workflow"
	checkScannerConfig = "scanner_config"
	checkScannerWeaken = "scanner_weakening"
	checkDependency    = "dependency_source"
	checkCompose       = "compose_file"
	checkMakefile      = "makefile"
)

// contentClasses lists the classes a finding can have.
func contentClasses() []string {
	return []string{
		classUnparseable, classOversize, classLifecycle, classInsecure, classRawIP, classTempDir, classUnknownHost, classExec, classPRTarget, classRemoved,
		classTLSOff, classDepSource, classHostAccess, classAllowlisted, classSourceSwap, classFloatingRev, classSecretOut, classExempted,
	}
}

// contentText is new text for one file.
type contentText struct {
	// path is the absolute path of the file.
	path string
	// text is what is written and old what it replaces: the previous file for
	// a whole write when it could be read, the replaced text for a fragment.
	text, old string
	// context is the file as it stands, for a fragment whose meaning depends on
	// the rest of the file (the trigger of a workflow). It is empty when unknown.
	context string
	// fragment is true when text is a piece of the file, not the whole file.
	fragment bool
	// unreadable is true when the call named the text in a form that cannot be read.
	unreadable bool
}

// contentFinding is one thing an analyser found in a text.
type contentFinding struct {
	// Check names the rule that judges the finding.
	Check string
	// Verdict is ask or deny.
	Verdict Verdict
	// Class says what was found, Subject names it (a script, a host) and Path
	// is the file.
	Class, Subject, Path string
}

// contentResult is what an analyser returns for one text.
type contentResult struct {
	Findings []contentFinding
	// Scripts are shell texts found in the new text, for the shell engine.
	Scripts []string
}

// contentAnalyzer reads the new text of files of one format. It is a pure
// function of its input: no file system, no state between calls.
type contentAnalyzer interface {
	// Check names the check of the findings. It is the name the format
	// config and the rules use.
	Check() string
	// Analyze judges text that is no larger than the configured limit.
	Analyze(in contentText) contentResult
}

// contentFactory builds an analyser from the config and the shared lists.
type contentFactory func(cfg *ContentCfg, d *deps) (contentAnalyzer, error)

// contentFactories is the registry of analysers by format name. It is a
// function, not a variable, so nothing global can change behind the engine.
func contentFactories() map[string]contentFactory {
	return map[string]contentFactory{
		checkLifecycle:     buildLifecycleAnalyzer,
		checkRegistryFile:  buildRegistryAnalyzer,
		checkBuildScript:   buildBuildScriptAnalyzer,
		checkWorkflow:      buildWorkflowAnalyzer,
		checkScannerConfig: buildScannerAnalyzer,
		checkScannerWeaken: buildScannerWeakAnalyzer,
		checkDependency:    buildDependencyAnalyzer,
		checkCompose:       buildComposeAnalyzer,
		checkMakefile:      buildMakefileAnalyzer,
	}
}

type contentEntry struct {
	files    []string
	analyzer contentAnalyzer
}

// contentSet routes texts to the analysers of their files.
type contentSet struct {
	entries []contentEntry
	cfg     ContentCfg
}

func newContentSet(cfg *Config, d *deps) (*contentSet, error) {
	factories := contentFactories()
	s := &contentSet{cfg: cfg.Content}
	for _, f := range cfg.Content.Formats {
		a, err := factories[f.Analyzer](&s.cfg, d)
		if err != nil {
			return nil, fmt.Errorf("policy: content analyser %s: %w", f.Analyzer, err)
		}
		s.entries = append(s.entries, contentEntry{files: lowerAll(f.Files), analyzer: a})
	}
	return s, nil
}

// matching lists the analysers that read the file at p.
func (s *contentSet) matching(p string) []contentAnalyzer {
	if s == nil {
		return nil
	}
	var out []contentAnalyzer
	for _, e := range s.entries {
		if matchesFile(e.files, p) {
			out = append(out, e.analyzer)
		}
	}
	return out
}

// analyze runs every analyser of the file on the text. Text over the limit and
// text in an unreadable form is not analysed: it asks, because it cannot be
// judged.
func (s *contentSet) analyze(in contentText) contentResult {
	var res contentResult
	for _, a := range s.matching(in.path) {
		switch {
		case in.unreadable:
			res.Findings = append(res.Findings, s.unjudged(a, in.path, classUnparseable))
		case len(in.text) > s.cfg.MaxBytes:
			res.Findings = append(res.Findings, s.unjudged(a, in.path, classOversize))
		default:
			r := a.Analyze(in)
			res.Findings = append(res.Findings, r.Findings...)
			res.Scripts = append(res.Scripts, r.Scripts...)
		}
	}
	for i := range res.Findings {
		res.Findings[i].Path = in.path
	}
	return res
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, p := range in {
		out[i] = strings.ToLower(p)
	}
	return out
}

// matchesFile says whether a path is one of the files. A pattern without a
// slash is matched against the base name, one with a slash against the end of
// the path, both without case.
func matchesFile(patterns []string, p string) bool {
	p = strings.ToLower(p)
	base := path.Base(p)
	for _, pat := range patterns {
		switch {
		case !strings.Contains(pat, "/"):
			if wildMatch(pat, base) {
				return true
			}
		case wildMatch(pat, p) || wildMatch("*/"+pat, p):
			return true
		}
	}
	return false
}

func (s *contentSet) unjudged(a contentAnalyzer, p, class string) contentFinding {
	return contentFinding{Check: a.Check(), Verdict: Ask, Class: class, Subject: path.Base(p), Path: p}
}

// contentUnits attaches the findings to the units that write a file and
// returns the shell units of the scripts found. Only the units given are
// read, so a script that writes a manifest is not followed further.
func (e *Engine) contentUnits(base *unit, units []*unit) []*unit {
	var extra []*unit
	for _, u := range units {
		var texts []contentText
		switch {
		case u.kind == unitFile && u.write:
			texts = e.fileTexts(u)
		case u.kind == unitCommand:
			texts = e.commandTexts(u)
		}
		for _, t := range texts {
			res := e.content.analyze(t)
			u.findings = append(u.findings, res.Findings...)
			for _, s := range res.Scripts {
				extra = append(extra, e.shellUnits(base, s)...)
			}
		}
	}
	return extra
}

// fileTexts reads the new text of a file tool call. A call without an input
// (an example that names only a path) has no text to read.
func (e *Engine) fileTexts(u *unit) []contentText {
	in := u.call.Input
	if len(e.content.matching(u.path)) == 0 || in == nil {
		return nil
	}
	f := e.content.cfg.Fields
	var out []contentText
	if v, ok := in[f.Whole]; ok {
		out = append(out, e.wholeText(u.path, v))
	}
	if v, ok := in[f.New]; ok {
		out = append(out, fragmentText(u.path, v, in[f.Old]))
	}
	if v, ok := in[f.Edits]; ok {
		out = append(out, e.editTexts(u.path, v)...)
	}
	for i := range out {
		if out[i].fragment {
			out[i].context = e.previous(u.path)
		}
	}
	return out
}

func (e *Engine) wholeText(p string, v any) contentText {
	s, ok := v.(string)
	if !ok {
		return contentText{path: p, unreadable: true}
	}
	return contentText{path: p, text: s, old: e.previous(p)}
}

// previous reads the file as it is now, to tell what a rewrite changes. A file
// that is missing, unreadable or over the limit counts as empty, so every
// script in the new text is then new.
func (e *Engine) previous(p string) string {
	raw, err := e.fs.ReadFile(p)
	if err != nil || len(raw) > e.content.cfg.MaxBytes {
		return ""
	}
	return string(raw)
}

func fragmentText(p string, v, old any) contentText {
	s, ok := v.(string)
	if !ok {
		return contentText{path: p, unreadable: true, fragment: true}
	}
	o, _ := old.(string)
	return contentText{path: p, text: s, old: o, fragment: true}
}

func (e *Engine) editTexts(p string, v any) []contentText {
	list, ok := v.([]any)
	if !ok {
		return []contentText{{path: p, unreadable: true, fragment: true}}
	}
	f := e.content.cfg.Fields
	out := make([]contentText, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			out = append(out, contentText{path: p, unreadable: true, fragment: true})
			continue
		}
		out = append(out, fragmentText(p, m[f.New], m[f.Old]))
	}
	return out
}
