package spec

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Validate checks every field of l and reports all problems at once.
func (l *Limits) Validate() error {
	p := l.validateEngine()
	p = append(p, l.validatePlaceholder()...)
	p = append(p, l.SystemRules.validate()...)
	p = append(p, l.Unavailable.validate("unavailable")...)
	p = append(p, l.validateRepeat()...)
	p = append(p, l.validateScanners()...)
	if _, ok := l.Decode.Priority(l.Priorities); !ok {
		p = append(p, fmt.Errorf("decode.min_priority must be generic, context or specific, got %q", l.Decode.MinPriority))
	}
	p = append(p, l.validateLiteralRules()...)
	return joinProblems(p)
}

func (l *Limits) validateLiteralRules() []error {
	if len(l.LiteralRules) == 0 {
		return []error{errors.New("literal_rules must not be empty")}
	}
	var p []error
	seen := map[string]bool{}
	for _, id := range l.LiteralRules {
		if id == "" || seen[id] {
			p = append(p, fmt.Errorf("literal_rules entry %q is empty or repeated", id))
		}
		seen[id] = true
	}
	return p
}

func positive(name string, v int) []error {
	if v <= 0 {
		return []error{fmt.Errorf("%s must be positive, got %d", name, v)}
	}
	return nil
}

func (l *Limits) validateEngine() []error {
	var p []error
	p = append(p, positive("max_input", l.MaxInput)...)
	p = append(p, positive("chunk_size", l.ChunkSize)...)
	p = append(p, positive("chunk_overlap", l.ChunkOverlap)...)
	p = append(p, positive("max_matches_per_rule", l.MaxMatchesPerRule)...)
	p = append(p, positive("seed_window", l.SeedWindow)...)
	p = append(p, positive("max_passes", l.MaxPasses)...)
	if l.ChunkOverlap >= l.ChunkSize {
		p = append(p, errors.New("chunk_overlap must be smaller than chunk_size"))
	}
	pr := l.Priorities
	if pr.Generic <= 0 || pr.Generic >= pr.Context || pr.Context >= pr.Specific {
		p = append(p, errors.New("priorities must satisfy 0 < generic < context < specific"))
	}
	return p
}

func (l *Limits) validatePlaceholder() []error {
	pl := l.Placeholder
	var p []error
	if pl.Prefix == "" || pl.Suffix == "" {
		p = append(p, errors.New("placeholder prefix and suffix must not be empty"))
	}
	if !strings.HasSuffix(pl.Prefix, ":") || strings.ContainsAny(pl.Prefix+pl.Suffix, " \t\r\n") {
		p = append(p, fmt.Errorf("placeholder %q ... %q must end the prefix with a colon and hold no blanks", pl.Prefix, pl.Suffix))
	}
	if strings.Contains(pl.Suffix, pl.Prefix) || strings.Contains(pl.Prefix, pl.Suffix) {
		p = append(p, errors.New("placeholder prefix and suffix must not contain each other"))
	}
	return p
}

func (s SystemRules) validate() []error {
	ids := newIDSet("system rule")
	var p []error
	for _, id := range s.list() {
		if id == s.EnvSecret && id != "" {
			continue // Shares its id with the context rule of the same name by design.
		}
		if err := ids.add(id); err != nil {
			p = append(p, err)
		}
	}
	if !ValidID(s.EnvSecret) {
		p = append(p, fmt.Errorf("system rule id %q is not well formed", s.EnvSecret))
	}
	return p
}

func (s SystemRules) list() []string {
	return []string{
		s.Oversize, s.ScanLimit, s.PrivateKey, s.EnvSecret, s.EnvDumpValue,
		s.KubernetesSecretData, s.TerraformSensitive,
	}
}

// Lookup returns the id stored under the data file key, such as "scan_limit".
func (s SystemRules) Lookup(key string) (string, bool) {
	m := map[string]string{
		"oversize": s.Oversize, "scan_limit": s.ScanLimit, "private_key": s.PrivateKey,
		"env_secret": s.EnvSecret, "env_dump_value": s.EnvDumpValue,
		"kubernetes_secret_data": s.KubernetesSecretData, "terraform_sensitive": s.TerraformSensitive,
	}
	id, ok := m[key]
	return id, ok
}

func (l *Limits) validateRepeat() []error {
	r := l.Repeat
	var p []error
	p = append(p, positive("repeat.min_len", r.MinLen)...)
	p = append(p, positive("repeat.max_len", r.MaxLen)...)
	p = append(p, positive("repeat.max_secrets", r.MaxSecrets)...)
	p = append(p, positive("repeat.max_per_secret", r.MaxPerSecret)...)
	p = append(p, positive("repeat.max_scan", r.MaxScan)...)
	if r.MinLen > r.MaxLen {
		p = append(p, errors.New("repeat.min_len must not exceed repeat.max_len"))
	}
	for _, key := range r.Skip {
		if _, ok := l.SystemRules.Lookup(key); !ok {
			p = append(p, fmt.Errorf("repeat.skip names unknown system rule %q", key))
		}
	}
	return p
}

func (l *Limits) validateScanners() []error {
	s := l.Scanners
	p := s.PEM.validate()
	p = append(p, s.Env.validate()...)
	p = append(p, s.Kubernetes.validate()...)
	p = append(p, s.Docker.validate()...)
	p = append(p, s.Terraform.validate()...)
	p = append(p, positive("scanners.json.max_value", s.JSON.MaxValue)...)
	return p
}

func (s PEM) validate() []error {
	var p []error
	for name, v := range map[string]string{"guard": s.Guard, "begin": s.Begin, "end": s.End, "dashes": s.Dashes} {
		if v == "" {
			p = append(p, fmt.Errorf("scanners.pem.%s must not be empty", name))
		}
	}
	p = append(p, positive("scanners.pem.min_body", s.MinBody)...)
	p = append(p, positive("scanners.pem.label_scan", s.LabelScan)...)
	p = append(p, positive("scanners.pem.header_name_max", s.HeaderNameMax)...)
	if len(s.LabelSuffixes) == 0 {
		p = append(p, errors.New("scanners.pem.label_suffixes must not be empty"))
	}
	return p
}

func (s Env) validate() []error {
	var p []error
	if s.Guard == "" {
		p = append(p, errors.New("scanners.env.guard must not be empty"))
	}
	p = append(p, positive("scanners.env.block_min", s.BlockMin)...)
	p = append(p, positive("scanners.env.dump.min_len", s.Dump.MinLen)...)
	if s.Dump.MaxLen < s.Dump.MinLen || s.Dump.MinEntropy <= 0 {
		p = append(p, errors.New("scanners.env.dump needs max_len >= min_len and a positive min_entropy"))
	}
	return p
}

func (s Kubernetes) validate() []error {
	var p []error
	if s.Guard == "" || s.DocumentSeparator == "" {
		p = append(p, errors.New("scanners.kubernetes guard and document_separator must not be empty"))
	}
	p = append(p, positive("scanners.kubernetes.max_matches", s.MaxMatches)...)
	for name, v := range s.patterns() {
		if v == "" {
			p = append(p, fmt.Errorf("scanners.kubernetes.%s must not be empty", name))
		}
	}
	return p
}

func (s Docker) validate() []error {
	if s.Guard == "" || s.Key == "" {
		return []error{errors.New("scanners.docker guard and key must not be empty")}
	}
	return nil
}

func (s Terraform) validate() []error {
	var p []error
	if s.Guard == "" || s.ValueKey == "" || s.SensitiveValuesKey == "" {
		p = append(p, errors.New("scanners.terraform guard and keys must not be empty"))
	}
	p = append(p, positive("scanners.terraform.value_window", s.ValueWindow)...)
	p = append(p, positive("scanners.terraform.max_keys", s.MaxKeys)...)
	p = append(p, positive("scanners.terraform.max_matches", s.MaxMatches)...)
	if s.SensitivePattern == "" {
		p = append(p, errors.New("scanners.terraform.sensitive_pattern must not be empty"))
	}
	return p
}

func (s Kubernetes) patterns() map[string]string {
	return map[string]string{
		"kind_pattern": s.KindPattern, "yaml_map_key_pattern": s.YAMLMapKeyPattern,
		"yaml_entry_pattern": s.YAMLEntryPattern, "json_data_key_pattern": s.JSONDataKeyPattern,
	}
}

// CheckPatterns compiles every regular expression of the scanners. The runtime
// compiles them on first use, so this full check runs in tests and strict
// start-up, where its cost does not matter.
func (l *Limits) CheckPatterns() error {
	var p []error
	all := l.Scanners.Kubernetes.patterns()
	all["terraform.sensitive_pattern"] = l.Scanners.Terraform.SensitivePattern
	for name, re := range all {
		if _, err := regexp.Compile(re); err != nil {
			p = append(p, fmt.Errorf("scanners %s: %w", name, err))
		}
	}
	return joinProblems(p)
}

func (v Verdict) validate(name string) []error {
	if !ValidID(v.Rule) || v.Category == "" || v.Why == "" {
		return []error{fmt.Errorf("%s needs a well formed rule id, a category and a reason", name)}
	}
	return nil
}
