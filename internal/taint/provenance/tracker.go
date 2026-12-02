package provenance

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/taint"
)

// Tracker is what the app layer uses: extraction and storage together.
type Tracker struct {
	cfg Config
	x   *Extractor
	st  *Store
	fs  taint.FS
}

// New builds a tracker for the state directory dir.
func New(dir string, cfg Config, tcfg taint.Config, deps Deps) (*Tracker, error) {
	x, err := NewExtractor(cfg)
	if err != nil {
		return nil, err
	}
	return &Tracker{cfg: cfg, x: x, st: NewStore(dir, cfg, tcfg, deps), fs: deps.FS}, nil
}

// Open wires the embedded configuration and the real machine. The directory
// must be one the taint store has opened, so it is already known to be private.
func Open(dir string) (*Tracker, error) {
	cfg, err := DefaultConfig()
	if err != nil {
		return nil, err
	}
	tcfg, err := taint.DefaultConfig()
	if err != nil {
		return nil, err
	}
	return New(dir, cfg, tcfg, Deps{Deps: taint.SystemDeps(tcfg), Rand: rand.Reader})
}

// Record remembers the values of an untrusted tool output. The values of the
// call that produced it are left out: the agent already talked to that host.
func (t *Tracker) Record(session, tool string, response json.RawMessage, input map[string]any) error {
	vals := t.x.Extract(responseText(response, t.cfg.Limits.MaxText))
	if len(vals) == 0 {
		return nil
	}
	own := t.x.ExtractLeaves(inputLeaves(input, nil, t.cfg.Limits.MaxInput))
	vals = slices.DeleteFunc(vals, func(v Value) bool {
		return slices.Contains(own, v) || (v.Kind == KindURL && slices.Contains(own, Value{KindHost, needle(v)}))
	})
	return t.st.Record(session, Origin{Tool: tool}, vals)
}

// LearnPrompt remembers the values of a prompt the user wrote.
func (t *Tracker) LearnPrompt(session, prompt string) error {
	return t.st.NoteUser(session, t.x.Extract(prompt))
}

// Escalates reports whether a hit of kind k raises an allow to ask.
func (t *Tracker) Escalates(k Kind) bool { return slices.Contains(t.cfg.EscalateAllow, k) }

// Checked reports whether calls of tool are looked at.
func (t *Tracker) Checked(tool string) bool {
	c := t.cfg.CheckedTools
	return slices.Contains(c.Shell, tool) || slices.Contains(c.Names, tool) ||
		slices.ContainsFunc(c.Prefixes, func(p string) bool { return strings.HasPrefix(tool, p) })
}

// Check returns the values of a call that came from untrusted output and are
// new to the user. No file is read when the call carries no candidate value.
func (t *Tracker) Check(session, tool, projectDir string, input map[string]any) ([]Hit, error) {
	if !t.Checked(tool) {
		return nil, nil
	}
	leaves := inputLeaves(input, t.cfg.SkipFields, t.cfg.Limits.MaxInput)
	vals := t.x.ExtractLeaves(leaves)
	if slices.Contains(t.cfg.CheckedTools.Shell, tool) && !t.x.p.execCtx.MatchString(strings.Join(leaves, "\n")) {
		vals = slices.DeleteFunc(vals, func(v Value) bool { return networkKind(v.Kind) })
	}
	hits, err := t.st.Match(session, vals)
	if err != nil || len(hits) == 0 {
		return hits, err
	}
	known := t.projectText(projectDir)
	return slices.DeleteFunc(hits, func(h Hit) bool { return known != "" && strings.Contains(known, needle(h.val)) }), nil
}

func networkKind(k Kind) bool {
	return k == KindURL || k == KindHost || k == KindIP || k == KindEmail
}

// needle is the text looked for in the project files: a URL counts by its host.
func needle(v Value) string {
	switch v.Kind {
	case KindURL:
		_, rest, ok := strings.Cut(v.Text, "://")
		if !ok {
			rest = v.Text
		}
		return hostOf(rest)
	case KindCommand, KindPath:
		return "\x00" // never in a text file
	case KindHost, KindIP, KindEmail, KindPackage:
	}
	return v.Text
}

// projectText is the lower case content of the project's lockfiles and
// manifests, or "" when there is none.
func (t *Tracker) projectText(dir string) string {
	if dir == "" {
		return ""
	}
	var b strings.Builder
	for _, name := range t.cfg.ProjectFiles {
		data, err := t.fs.ReadLimited(filepath.Join(dir, name), t.cfg.Limits.MaxProjectFile)
		if err == nil {
			b.Write(bytes.ToLower(data))
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// responseText flattens the string fields of a tool response.
func responseText(raw json.RawMessage, limit int) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw[:min(len(raw), limit)])
	}
	var b strings.Builder
	walk(v, &b, limit)
	return b.String()
}

// inputLeaves returns the string fields of a tool input, skipping the named
// top level fields.
func inputLeaves(in map[string]any, skip []string, limit int) []string {
	keys := make([]string, 0, len(in))
	for k := range in {
		if !slices.Contains(skip, k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		walk(in[k], &b, limit)
	}
	if b.Len() == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
}

// walk appends every string below v to b, one per line, until limit bytes.
// Map keys are visited in sorted order so the text is stable.
func walk(v any, b *strings.Builder, limit int) {
	if b.Len() >= limit {
		return
	}
	switch t := v.(type) {
	case string:
		b.WriteString(t)
		b.WriteByte('\n')
	case []any:
		for _, e := range t {
			walk(e, b, limit)
		}
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(t[k], b, limit)
		}
	}
}
