package policy

import "strings"

// QuickReject is the data of the quick reject, see data/defaults.yaml.
type QuickReject struct {
	Enabled bool `yaml:"enabled"`
	// MaxBytes is the longest command the quick reject looks at.
	MaxBytes int `yaml:"max_bytes"`
	// Alphabet holds the bytes a command may contain and Separators the ones
	// among them that end a simple command. Any other byte, such as a dollar
	// sign, a backtick, a quote, a slash or a redirect, hands the command to
	// the full analysis, so shell tricks never get past the scan.
	Alphabet   string `yaml:"alphabet"`
	Separators string `yaml:"separators"`
	// SafeCommands are the command words that no rule is about and that read
	// no file, so a line of only these words needs no analysis.
	SafeCommands []string `yaml:"safe_commands"`
}

// quickReject decides, without parsing and without allocating, that a command
// cannot match any rule. It is conservative: it only says "nothing to see" for a
// line whose every word is plain, whose every command word is a known harmless
// one, and in which no word is one a rule names. Everything else, including
// eval, source, process substitution and any expansion, goes to the analysis.
type quickReject struct {
	enabled  bool
	maxBytes int
	alphabet [256]bool
	// separators are the bytes that end a simple command.
	separators string
	safe       map[string]struct{}
	// danger maps every command word that a loaded rule names (commands,
	// wrappers, pipeline sources and sinks, exact allows) to the pack or layer
	// of the rule, so a word of any rule family forces the analysis.
	danger map[string]string
}

func newQuickReject(c QuickReject) *quickReject {
	q := &quickReject{enabled: c.Enabled, maxBytes: c.MaxBytes, safe: toSet(c.SafeCommands), danger: map[string]string{}}
	for i := 0; i < len(c.Alphabet); i++ {
		q.alphabet[c.Alphabet[i]] = true
	}
	q.separators = c.Separators
	return q
}

// addRule records the command words a rule is about.
func (q *quickReject) addRule(spec *RuleSpec, d *deps) {
	family, _, _ := strings.Cut(spec.ID, ".")
	if judgesAnyLine(spec) {
		q.enabled = false
		return
	}
	words := append(append(append(append([]string(nil), spec.Commands...), spec.Wrappers...), spec.Sources...), spec.Sinks...)
	if len(spec.Exact) > 0 {
		words = append(words, spec.Exact[0])
	}
	expanded, err := d.expand(words)
	if err != nil {
		// A list that cannot be read must not narrow the scan.
		q.enabled = false
		return
	}
	for _, w := range expanded {
		q.danger[strings.TrimSuffix(strings.ToLower(w), ".exe")] = family
	}
}

// skip reports that the command cannot match any rule, so the analysis can be left out.
func (q *quickReject) skip(cmd string) bool {
	if !q.enabled || cmd == "" || len(cmd) > q.maxBytes {
		return false
	}
	for i := 0; i < len(cmd); i++ {
		if !q.alphabet[cmd[i]] {
			return false
		}
	}
	return q.segmentsOK(cmd)
}

// segmentsOK walks the simple commands of a line made of alphabet bytes and
// the operators between them.
func (q *quickReject) segmentsOK(cmd string) bool {
	for rest := cmd; ; {
		seg, op, tail := q.cut(rest)
		if strings.TrimSpace(seg) == "" || !q.segmentOK(seg) {
			return false
		}
		if op == "" {
			return true
		}
		if !validOperator(op) {
			return false
		}
		if strings.TrimSpace(tail) == "" {
			// Only a terminator may end a line, bash rejects a dangling && || or |.
			return op == ";" || op == "&"
		}
		rest = tail
	}
}

// cut splits s at the first run of separator bytes into the segment before it,
// the run itself (empty when there is none) and the rest.
func (q *quickReject) cut(s string) (seg, op, rest string) {
	start := strings.IndexAny(s, q.separators)
	if start < 0 {
		return s, "", ""
	}
	end := start
	for end < len(s) && strings.IndexByte(q.separators, s[end]) >= 0 {
		end++
	}
	return s[:start], s[start:end], s[end:]
}

// segmentOK checks the words of one simple command: the first is the command word.
func (q *quickReject) segmentOK(seg string) bool {
	for first := true; ; first = false {
		seg = strings.TrimLeft(seg, " ")
		if seg == "" {
			return true
		}
		end := strings.IndexByte(seg, ' ')
		if end < 0 {
			end = len(seg)
		}
		if !q.wordOK(seg[:end], first) {
			return false
		}
		seg = seg[end:]
	}
}

// wordOK checks one word. A command word must be a known harmless one, and no
// word may be named by a rule.
func (q *quickReject) wordOK(w string, command bool) bool {
	if _, ok := q.danger[w]; ok {
		return false
	}
	if command {
		_, ok := q.safe[w]
		return ok
	}
	return true
}

// validOperator reports whether op is one control operator that bash accepts
// between two commands. Anything else, such as a doubled terminator, is a
// syntax error, and a line holding it is not for the quick reject to wave
// through: the full analysis marks it unparseable and the rules ask.
func validOperator(op string) bool {
	switch op {
	case ";", "&", "&&", "||", "|", "|&":
		return true
	}
	return false
}

// judgesAnyLine reports an argv rule that names no command, wrapper, tool,
// path, host or assignment, so only its flags or words select the line. The
// scan cannot tell which words such a rule is about, so it stands down. A rule
// that names a path, a host or an assignment needs a character the alphabet
// leaves out (a slash, a dot, an at sign) or a command that reads or writes a
// file, and the safe commands do neither.
func judgesAnyLine(spec *RuleSpec) bool {
	if spec.Kind != "" && spec.Kind != defaultKind || spec.Verdict == Allow {
		return false
	}
	return len(spec.Commands)+len(spec.Tools)+len(spec.Wrappers)+len(spec.PathsAny)+len(spec.HostsAny)+len(spec.HostsOther)+len(spec.AssignsAny)+len(spec.AssignsUnknown) == 0 && !spec.BareHosts
}
