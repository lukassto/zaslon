package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// Rule id prefixes of the policy layers.
const (
	userPrefix    = "user."
	projectPrefix = "project."
)

// addLayers appends the rules of the policy files in the order of
// [Engine.sources]. A file with user rights that cannot be used stops the
// build, because the person relies on it: the hook then asks for every call
// until it is fixed. A project file that cannot be used is left out and
// explained in every Trace.
func (e *Engine) addLayers(reg Registry, d *deps, opts Options) error {
	ld := &ruleLoader{base: e, reg: reg, seen: map[string]struct{}{}, check: true, scoped: true}
	for _, r := range e.rules {
		ld.seen[r.ID()] = struct{}{}
	}
	for _, c := range e.sources(opts) {
		info, err := e.applyFile(c, ld, d, opts)
		if info.Path != "" {
			e.files = append(e.files, info)
		}
		if err != nil && !opts.tolerant {
			return err
		}
	}
	return nil
}

// readPolicy reads a policy file. A missing file is not an error.
func (e *Engine) readPolicy(path string) ([]byte, bool, error) {
	raw, err := e.fs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("policy: read policy: %w", err)
	}
	if len(raw) > e.cfg.Limits.MaxPolicyBytes {
		return nil, false, fmt.Errorf("policy: policy file %s is larger than %d bytes", path, e.cfg.Limits.MaxPolicyBytes)
	}
	return raw, true, nil
}

// applyFile loads one policy file. The error is set for a file with user
// rights that is not usable, the info says what happened in every case. A file
// that does not exist yields an empty info.
func (e *Engine) applyFile(c policySource, ld *ruleLoader, d *deps, opts Options) (FileInfo, error) {
	info := FileInfo{Path: c.path, Authority: c.auth, NeedsPin: c.auth.needsPin()}
	hash := "unknown"
	reject := func(err error) (FileInfo, error) {
		info.Problem = err.Error()
		if c.auth.userRights() {
			return info, fmt.Errorf("policy: %s policy %s: %w", c.auth, c.path, err)
		}
		e.note(e.msgs.projectInvalid, map[string]string{"hash": hash, "detail": err.Error(), "path": c.path})
		return info, nil
	}
	if c.problem != "" {
		return reject(errors.New(c.problem))
	}
	raw, found, err := e.readPolicy(c.path)
	if err != nil {
		return reject(err)
	}
	if !found {
		return FileInfo{}, nil
	}
	info.Hash = Hash(raw)
	hash = info.Hash
	info.Pinned = !c.auth.needsPin() || e.pinned(opts.Trust, c, hash)
	if !info.Pinned {
		if c.auth.userRights() {
			return reject(errors.New("the file is in a trusted tree and must be pinned, run zaslon trust on it"))
		}
		info.Problem = "not pinned"
		e.note(e.msgs.projectUnpinned, map[string]string{"hash": hash, "path": c.path})
		return info, nil
	}
	var ignored []string
	dropped := &ignored
	if c.auth.userRights() {
		dropped = nil
	}
	rules, err := e.policyRules(c.path, raw, ld, d, c.auth, dropped)
	if err != nil {
		return reject(err)
	}
	for _, id := range ignored {
		e.note(e.msgs.projectAllowIgnore, map[string]string{"rule": id})
	}
	e.rules = append(e.rules, rules...)
	info.Loaded, info.Rules = true, len(rules)
	return info, nil
}

// pinned reports whether a person pinned the file under the name it is read by
// or under its real name, so a project that is reached through a link finds the
// pin made for either spelling. The project policy of the project directory
// also counts when its hash is pinned for any path: earlier versions asked the
// pin store by hash only, so a pin made for another spelling of the path, or
// before the project moved, keeps working for this one file and nothing else.
func (e *Engine) pinned(ts TrustStore, c policySource, hash string) bool {
	if ts == nil {
		return false
	}
	if ts.PinnedAt(c.path, hash) {
		return true
	}
	if real, err := e.fs.EvalSymlinks(c.path); err == nil && real != c.path && ts.PinnedAt(real, hash) {
		return true
	}
	return c.nearest && c.auth == AuthorityProject && ts.Pinned(hash)
}

func (e *Engine) note(t Template, vals map[string]string) {
	e.notes = append(e.notes, t.render(func(n string) string { return vals[n] }, e.cfg.Limits.MaxPlaceholderBytes))
}

// policyRules decodes, validates and builds the rules of a policy file. A
// non-nil dropped collects the ids of allow rules that the layer may not use.
// The file facts it declares stay declared only when the whole file loads.
func (e *Engine) policyRules(path string, raw []byte, ld *ruleLoader, d *deps, auth Authority, dropped *[]string) (rules []Rule, err error) {
	prefix := auth.prefix()
	pf, err := decodePolicyFile(path, raw)
	if err != nil {
		return nil, err
	}
	declared := e.cfg.Context.FileFacts
	defer func() {
		if err != nil {
			e.cfg.Context.FileFacts = declared
		}
	}()
	if len(pf.Rules) > e.cfg.Limits.MaxRulesPerPolicy {
		return nil, fmt.Errorf("policy file has more than %d rules", e.cfg.Limits.MaxRulesPerPolicy)
	}
	if err := checkMonitor(pf.Monitor); err != nil {
		return nil, err
	}
	file, err := scopeOf(pf.AppliesIn, pf.NotAppliesIn)
	if err != nil {
		return nil, err
	}
	if err := e.declareFacts(pf.FileFacts, auth); err != nil {
		return nil, err
	}
	sd := d.scoped(pf.Lists)
	for i := range pf.Rules {
		spec := &pf.Rules[i]
		if dropped != nil && layerMayNotUse(spec) {
			*dropped = append(*dropped, spec.ID)
			continue
		}
		if err := e.checkKind(spec); err != nil {
			return nil, err
		}
		r, err := ld.buildIn(sd, spec, prefix, file)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	// Collected only after every rule built, so a file that is ignored as a
	// whole contributes no monitored rules either.
	e.monitor = append(e.monitor, pf.Monitor...)
	return rules, nil
}

// monitorRef is the shape of a monitor entry: a rule id or a pack with ".*".
var monitorRef = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_*-]+)*$`)

func checkMonitor(refs []string) error {
	for _, r := range refs {
		if !monitorRef.MatchString(r) {
			return fmt.Errorf("monitor entry %q is not a rule id or a pack such as git.*", r)
		}
	}
	return nil
}

// MonitorRules returns the rule ids and packs that the applied user and
// project policy files ask to be observed only. A project file counts only
// when it is pinned, like every other part of it.
func (e *Engine) MonitorRules() []string { return append([]string(nil), e.monitor...) }

// checkKind keeps policy files to the kinds the config allows, and an allow
// to the exact kind.
func (e *Engine) checkKind(spec *RuleSpec) error {
	if spec.Redirect.IsSet() {
		return fmt.Errorf("rule %s: redirect is allowed in built-in rules only", spec.ID)
	}
	kind := spec.Kind
	if kind == "" {
		kind = defaultKind
		if spec.Verdict == Allow && spec.EscalateTo == "" {
			kind = "allow_exact"
			spec.Kind = kind
		}
	}
	if !containsString(e.cfg.PolicyKinds, kind) {
		return fmt.Errorf("rule %s: kind %q is not allowed in a policy file", spec.ID, kind)
	}
	if spec.Verdict == Allow && spec.EscalateTo == "" && kind != "allow_exact" {
		return fmt.Errorf("rule %s: an allow must use kind allow_exact with an exact command", spec.ID)
	}
	return nil
}

// layerMayNotUse reports whether a rule would allow something: a project
// policy may only ask or deny. An allow that only escalates never allows.
func layerMayNotUse(spec *RuleSpec) bool {
	return (spec.Verdict == Allow && spec.EscalateTo == "") || spec.Kind == "allow_exact" || spec.RelaxTo != ""
}

// Hash returns the lower-case hex SHA-256 of a policy file, the value a pin is
// made for.
func Hash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// declareFacts adds the file facts of a policy file to the settings of the
// probes, so the rules of this and of every later file can name them. Only a
// user policy file may declare one: a fact decides whether a relaxation
// applies, and a repository or a tree that says which file counts could make
// its own relaxation true.
func (e *Engine) declareFacts(facts []ctxfacts.FileFact, auth Authority) error {
	if len(facts) == 0 {
		return nil
	}
	if auth != AuthorityUser {
		return fmt.Errorf("file_facts are allowed in user policy files only, not in a file with %s authority", auth)
	}
	all := slices.Clone(e.cfg.Context.FileFacts)
	for _, f := range facts {
		if err := f.Validate(); err != nil {
			return err
		}
		if _, dup := (ctxfacts.Settings{FileFacts: all}).FindFileFact(f.Name); dup {
			return fmt.Errorf("file fact %s is declared twice", f.Name)
		}
		all = append(all, f)
	}
	if len(all) > e.cfg.Context.MaxFileFacts {
		return fmt.Errorf("more than %d file facts", e.cfg.Context.MaxFileFacts)
	}
	e.cfg.Context.FileFacts = all
	return nil
}
