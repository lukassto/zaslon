package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/secrets"
	"github.com/lukassto/zaslon/internal/untrusted"
)

// outcome says what happened to a tool response.
type outcome int

const (
	// outNone: nothing secret-shaped was found, the output stays as it is.
	outNone outcome = iota
	// outReplaced: secrets were found and a replacement in the host's shape exists.
	outReplaced
	// outUnsupported: secrets were found but the host's output shape for the
	// tool is not documented, so replacing it could be silently ignored or
	// corrupt the result. The caller adds a warning instead.
	outUnsupported
)

// redactResponse removes secrets from every string of a tool response and
// reports how many findings each rule had (counts only, never text).
//
// Replacement is limited to shapes the host documents or does not validate,
// checked against https://code.claude.com/docs/en/hooks on 2026-12-01:
//
//   - The shell tools of tools.yml (Bash, PowerShell): an object with string
//     stdout, stderr and the flags interrupted and isImage. Monitor answers
//     with a task id and no stdout, so its response has no secrets to replace
//     and a replacement is never attempted. The replacement keeps the whole object and
//     changes only strings, so the shape is the one the host sent.
//   - mcp__* tools: "passed through without schema validation", so the
//     structure is kept and only strings change.
//   - Every other tool (Read, Edit, Write, Grep, Glob, WebFetch, WebSearch,
//     Task, Agent): the page does not document the output object. The host
//     ignores a replacement that does not match a built-in tool's shape, so
//     none is attempted.
func redactResponse(tools toolCatalog, tool string, raw json.RawMessage) (any, map[string]int, outcome) {
	return redactResponseWith(tools, tool, raw, redactSecrets)
}

// stringRedactor redacts one string and counts what it removed by rule.
type stringRedactor func(s string, counts map[string]int) string

// redactSecrets is the redaction of secret-shaped text. It also replaces
// hidden and bidirectional characters by visible escapes and counts them
// under countHidden.
func redactSecrets(s string, counts map[string]int) string {
	return redactCollecting(s, counts, nil)
}

// span is the text and the rule of one redacted span.
type span struct{ text, rule string }

// redactCollecting is redactSecrets that also appends the text of every
// redacted span to found when it is not nil. The spans are only used to make
// fingerprints in memory and are never logged.
func redactCollecting(s string, counts map[string]int, found *[]span) string {
	out, findings := secrets.Redact(s)
	for _, f := range findings {
		counts[f.Rule]++
		if found != nil && f.Rule != secrets.RuleOversize && f.Rule != secrets.RuleScanLimit && f.Start >= 0 && f.End <= len(s) && f.Start < f.End {
			*found = append(*found, span{text: s[f.Start:f.End], rule: f.Rule})
		}
	}
	// Redaction runs first: a secret split by invisible characters is
	// redacted whole, and the escapes added here can then not leak a piece of it.
	out, hidden := untrusted.Neutralise(out)
	if hidden > 0 {
		counts[countHidden] += hidden
	}
	return out
}

// redactResponseWith is redactResponse with the redaction of each string
// chosen by the caller.
func redactResponseWith(tools toolCatalog, tool string, raw json.RawMessage, red stringRedactor) (any, map[string]int, outcome) {
	if len(raw) == 0 {
		return nil, nil, outNone
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, nil, outNone
	}
	counts := map[string]int{}
	clean := redactValue(v, counts, red)
	if len(counts) == 0 {
		return nil, nil, outNone
	}
	if !shapeKnown(tools, tool, clean) {
		return nil, counts, outUnsupported
	}
	return clean, counts, outReplaced
}

// shapeKnown reports whether a replacement of v is safe for the tool.
func shapeKnown(tools toolCatalog, tool string, v any) bool {
	switch {
	case strings.HasPrefix(tool, "mcp__"):
		return true
	case tools.shell(tool):
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		_, hasStdout := m["stdout"].(string)
		return hasStdout
	}
	return false
}

// redactValue returns a copy of v with every string redacted. Numbers keep
// their text (json.Number), so a round trip does not change them.
func redactValue(v any, counts map[string]int, red stringRedactor) any {
	switch t := v.(type) {
	case string:
		return red(t, counts)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = redactValue(item, counts, red)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = redactValue(item, counts, red)
		}
		return out
	default:
		return v
	}
}

// summarize renders counts as "rule-a x2, rule-b x1" in a stable order.
func summarize(counts map[string]int) string {
	ids := make([]string, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%s x%d", id, counts[id])
	}
	return strings.Join(parts, ", ")
}
