package secrets

import "strings"

// envLine is one parsed NAME=value line.
type envLine struct {
	name       string
	vStart     int  // Value start, inside quotes when quoted.
	vEnd       int  // Value end, exclusive.
	quoted     bool // The value was in quotes.
	upperShape bool // The name is a conventional upper case variable name.
}

// scanEnvLines finds secrets in environment-style output: env, printenv,
// export -p, declare -x, /proc/*/environ (NUL separated), .env files, YAML
// lists of NAME=value and docker compose environment blocks. The name stays
// readable so the agent can still see which variables exist.
func (s *structural) scanEnvLines(text string, out []hit) []hit {
	var block []envLine
	flush := func() {
		if len(block) >= s.p.Env.BlockMin {
			out = s.envBlockHits(text, block, out)
		}
		block = block[:0]
	}
	for pos := 0; pos < len(text); {
		end := pos
		for end < len(text) && text[end] != '\n' && text[end] != '\r' && text[end] != 0 {
			end++
		}
		if l, ok := s.parseEnvLine(text, pos, end); ok {
			block = append(block, l)
			out = s.envNamedHit(text, l, out)
		} else if end > pos {
			flush()
		}
		pos = end + 1
	}
	flush()
	return out
}

// envNamedHit redacts the value of a line whose name says it is a credential.
func (s *structural) envNamedHit(text string, l envLine, out []hit) []hit {
	kind := s.cls.classify(l.name)
	if kind == nameOther {
		return out
	}
	v := text[l.vStart:l.vEnd]
	if s.cls.plausible(kind, v, l.quoted, true) && !strings.Contains(v, s.prefix) {
		out = append(out, s.hit(s.ids.EnvSecret, l.vStart, l.vEnd, s.prios.Context))
	}
	return out
}

// envBlockHits redacts values of an environment dump that look like random
// secrets although their names do not say so.
func (s *structural) envBlockHits(text string, block []envLine, out []hit) []hit {
	d := s.p.Env.Dump
	for _, l := range block {
		if !l.upperShape {
			continue
		}
		v := text[l.vStart:l.vEnd]
		if len(v) < d.MinLen || len(v) > d.MaxLen || !tokenAlphabet(v) || shannon(v) < d.MinEntropy {
			continue
		}
		if letters, others := classes(v); letters == len(v) || others == 0 {
			continue
		}
		out = append(out, s.hit(s.ids.EnvDumpValue, l.vStart, l.vEnd, s.prios.Generic))
	}
	return out
}

// parseEnvLine recognises [- ][export |declare -x |typeset -x ]NAME=value in
// text[pos:end].
func (s *structural) parseEnvLine(text string, pos, end int) (envLine, bool) {
	i := skipListMarker(text, skipBlanks(text, pos, end), end)
	i += s.envPrefixLen(text[i:end])
	nameStart := i
	for i < end && isNameByte(text[i], i == nameStart) {
		i++
	}
	if i == nameStart || i >= end || text[i] != '=' {
		return envLine{}, false
	}
	vStart, vEnd, quoted := envValueSpan(text, i+1, end)
	if vEnd <= vStart {
		return envLine{}, false
	}
	name := text[nameStart:i]
	return envLine{name: name, vStart: vStart, vEnd: vEnd, quoted: quoted, upperShape: isUpperName(name)}, true
}

// skipListMarker skips a YAML list dash and the blanks after it.
func skipListMarker(text string, i, end int) int {
	if i+1 < end && text[i] == '-' && (text[i+1] == ' ' || text[i+1] == '\t') {
		return skipBlanks(text, i+2, end)
	}
	return i
}

// envPrefixLen returns the length of the declaration prefix of a line, such as
// "export ", or zero.
func (s *structural) envPrefixLen(line string) int {
	for _, prefix := range s.p.Env.Prefixes {
		if strings.HasPrefix(line, prefix) {
			return len(prefix)
		}
	}
	return 0
}

func skipBlanks(text string, i, end int) int {
	for i < end && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	return i
}

// envValueSpan returns the value of a NAME=value line: inside the quotes when
// the value is quoted, trimmed of trailing blanks otherwise.
func envValueSpan(text string, vStart, end int) (start, stop int, quoted bool) {
	if vStart < end && (text[vStart] == '"' || text[vStart] == '\'') {
		return vStart + 1, quoteEnd(text, vStart, end), true
	}
	vEnd := end
	for vEnd > vStart && (text[vEnd-1] == ' ' || text[vEnd-1] == '\t') {
		vEnd--
	}
	return vStart, vEnd, false
}

// quoteEnd returns the offset of the quote that closes the one at text[open],
// or end when the line ends first. A backslash escapes inside double quotes.
func quoteEnd(text string, open, end int) int {
	q := text[open]
	closeAt := open + 1
	for closeAt < end && text[closeAt] != q {
		if text[closeAt] == '\\' && q == '"' {
			closeAt++
		}
		closeAt++
	}
	return min(closeAt, end)
}
