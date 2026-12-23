package policy

import (
	"strings"

	"github.com/lukassto/zaslon/internal/ctxfacts"
)

// matchCtx carries one rule's view of one unit while its matchers run. The
// matchers record what they found in the fact fields so the rule can fill the
// placeholders of its texts.
type matchCtx struct {
	u     *unit
	style argvStyle
	av    *parsedArgv
	words int

	// facts for placeholders
	factPath, factHost, factArg, factVerb string
	// ctxVals are the context facts a gate looked at, by fact name.
	ctxVals map[string]ctxfacts.Value
}

// argv parses the command arguments once per rule and unit.
func (m *matchCtx) argv() *parsedArgv {
	if m.av == nil && m.u.cmd != nil {
		m.av = parseArgv(m.u.cmd, m.style)
	}
	return m.av
}

// operands are the positional arguments after the verb words of the rule. The
// URL of a fetch tool is its only operand, so a rule can match its text.
func (m *matchCtx) operands() []operand {
	if m.u.kind == unitURL {
		return []operand{{val: m.u.url}}
	}
	if av := m.argv(); av != nil {
		return av.operandsAfter(m.words)
	}
	return nil
}

// fact returns the value of a placeholder name.
func (m *matchCtx) fact(name string) string {
	switch name {
	case "cmd":
		return m.u.subject()
	case "path":
		return m.factPath
	case "host":
		return m.factHost
	case "arg":
		return m.factArg
	case "verb":
		return m.factVerb
	case "tool":
		return m.u.call.Tool
	default:
		return m.ctxVals[ctxFactOf(name)].Text
	}
}

// ctxFactOf names the context fact behind a placeholder, "" for none.
func ctxFactOf(placeholder string) string {
	switch placeholder {
	case "count":
		return ctxfacts.FactDirtyFiles
	case "branch":
		return ctxfacts.FactBranchProtected
	case "unmerged":
		return ctxfacts.FactBranchUnmerged
	case "overwritten":
		return ctxfacts.FactBranchOverwrite
	case "kube":
		return ctxfacts.FactKubeProd
	case "profile":
		return ctxfacts.FactCloudProd
	default:
		return ""
	}
}

// matcher tests one aspect of a unit.
type matcher interface {
	match(m *matchCtx) bool
}

// matchAll runs the matchers in order and stops at the first miss.
func matchAll(ms []matcher, m *matchCtx) bool {
	for _, x := range ms {
		if !x.match(m) {
			return false
		}
	}
	return true
}

// lowerBase is the lower-case base name of a command word or wrapper.
func lowerBase(s string) string {
	s = strings.ToLower(s)
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}
