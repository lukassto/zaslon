package window

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/popup/present"
	"github.com/lukassto/zaslon/internal/popup/text"
)

const (
	probePrefix    = "zaslon-popup: probe "
	learnPrefix    = "zaslon-popup: learn "
	redacted       = "[request]"
	minRedactChars = 6
)

var (
	insideNumbers = []string{"at_ms", "alpha", "content_alpha", "layer_opacity", "occlusion_visible", "visible", "key", "on_active_space", "window_number", "clicks_armed", "keys_armed", "gate_restarts", "alpha_fixes", "input_seen"} //nolint:gochecknoglobals // read-only table, never modified
	insideLists   = []string{"frame", "screen"}                                                                                                                                                                                         //nolint:gochecknoglobals // read-only table, never modified
	learnActions  = []string{"remember", "dismiss", "revoke"}                                                                                                                                                                           //nolint:gochecknoglobals // read-only table, never modified
	learnCode     = regexp.MustCompile(`^[a-z_]{1,40}$`)
)

func isNumber(v any) bool { _, ok := v.(float64); return ok }

func isNumbers(v any) bool {
	list, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range list {
		if !isNumber(x) {
			return false
		}
	}
	return true
}

func pick(data map[string]any, numbers, lists []string) map[string]any {
	out := map[string]any{}
	for _, k := range numbers {
		if v, ok := data[k]; ok && isNumber(v) {
			out[k] = v
		}
	}
	for _, k := range lists {
		if v, ok := data[k]; ok && isNumbers(v) {
			out[k] = v
		}
	}
	return out
}

// splitLines separates the script's diagnostic lines (those that start with
// prefix, parsed by keep) from the rest of its stderr.
func splitLines(stderr, prefix string, keep func(map[string]any) map[string]any) (records []map[string]any, rest string) {
	var others []string
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.HasPrefix(line, prefix) {
			others = append(others, line)
			continue
		}
		var data map[string]any
		if json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &data) != nil {
			continue
		}
		if r := keep(data); len(r) > 0 {
			records = append(records, r)
		}
	}
	return records, strings.TrimSuffix(strings.Join(others, "\n"), "\n")
}

// SplitProbes returns the script's probe records (numbers only, so no
// request text can pass) and the stderr text without those lines.
func SplitProbes(stderr string) ([]map[string]any, string) {
	return splitLines(stderr, probePrefix, func(d map[string]any) map[string]any { return pick(d, insideNumbers, insideLists) })
}

// SplitLearn returns what clicks on the suggestion row did: action, ok, error
// code and milliseconds, from a fixed vocabulary.
func SplitLearn(stderr string) ([]map[string]any, string) {
	return splitLines(stderr, learnPrefix, learnRecord)
}

func learnRecord(d map[string]any) map[string]any {
	rec := pick(d, []string{"ok", "ms"}, nil)
	if b, ok := d["ok"].(bool); ok {
		rec["ok"] = b
	}
	action, _ := d["action"].(string)
	for _, a := range learnActions {
		if a == action {
			rec["action"] = action
		}
	}
	if code, ok := d["code"].(string); ok && learnCode.MatchString(code) {
		rec["code"] = code
	}
	if _, has := rec["action"]; !has {
		return nil
	}
	return rec
}

// CleanStderr returns the script's stderr without the request text, on one
// line, cut to limit characters.
func CleanStderr(stderr string, req present.Request, payloadJSON string, limit int) string {
	out := strings.ReplaceAll(stderr, payloadJSON, redacted)
	values := append([]string{req.Project, req.PathFull, req.Sentence, req.Body, req.Reason}, req.Checks...)
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	for _, v := range values {
		if len([]rune(v)) >= minRedactChars {
			out = strings.ReplaceAll(out, v, redacted)
		}
	}
	r := []rune(text.Neutralise(strings.Join(strings.Fields(out), " ")))
	return string(r[:min(limit, len(r))])
}
