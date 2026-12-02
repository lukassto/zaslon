package secrets

import (
	"regexp"
	"strings"
	"sync"

	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

// structural runs the scanners that understand more than one line of context.
// They are single pass and each is guarded by a substring check so that
// ordinary text pays almost nothing. It is read-only after construction.
type structural struct {
	p      spec.Scanners
	ids    spec.SystemRules
	prios  spec.Priorities
	prefix string
	cls    *classifier

	reOnce sync.Once
	re     structuralRegexes
	reErr  error
}

// structuralRegexes are compiled on first use; most texts never need them.
type structuralRegexes struct {
	kubeKind, yamlMapKey, yamlEntry, jsonDataKey, terraformSensitive *regexp.Regexp
}

func newStructural(l *spec.Limits, cls *classifier) *structural {
	return &structural{p: l.Scanners, ids: l.SystemRules, prios: l.Priorities, prefix: l.Placeholder.Prefix, cls: cls}
}

// regexes compiles the scanner patterns once.
func (s *structural) regexes() (structuralRegexes, error) {
	s.reOnce.Do(func() {
		compile := func(p string) *regexp.Regexp {
			if s.reErr != nil {
				return nil
			}
			re, err := regexp.Compile(p)
			s.reErr = err
			return re
		}
		k := s.p.Kubernetes
		s.re = structuralRegexes{
			kubeKind:           compile(k.KindPattern),
			yamlMapKey:         compile(k.YAMLMapKeyPattern),
			yamlEntry:          compile(k.YAMLEntryPattern),
			jsonDataKey:        compile(k.JSONDataKeyPattern),
			terraformSensitive: compile(s.p.Terraform.SensitivePattern),
		}
	})
	return s.re, s.reErr
}

// scan appends the hits of every scanner whose guard text occurs.
func (s *structural) scan(text string, out []hit) []hit {
	if strings.Contains(text, s.p.PEM.Guard) {
		out = s.scanPEM(text, out)
	}
	if strings.Contains(text, s.p.Env.Guard) {
		out = s.scanEnvLines(text, out)
	}
	if strings.Contains(text, s.p.Kubernetes.Guard) || strings.Contains(text, s.p.Terraform.Guard) {
		out = s.scanRegexScanners(text, out)
	}
	if strings.Contains(text, s.p.Docker.Guard) {
		out = s.scanDockerEnv(text, out)
	}
	return out
}

// scanRegexScanners runs the scanners that need compiled patterns. A pattern
// that cannot compile fails closed: the whole text is redacted.
func (s *structural) scanRegexScanners(text string, out []hit) []hit {
	re, err := s.regexes()
	if err != nil {
		return append(out, hit{Finding{Rule: s.ids.ScanLimit, Start: 0, End: len(text)}, s.prios.Generic})
	}
	if strings.Contains(text, s.p.Kubernetes.Guard) {
		out = s.scanKubeSecrets(re, text, out)
	}
	if strings.Contains(text, s.p.Terraform.Guard) {
		out = s.scanTerraform(re, text, out)
	}
	return out
}

func (s *structural) hit(rule string, start, end, prio int) hit {
	return hit{Finding{Rule: rule, Start: start, End: end}, prio}
}
