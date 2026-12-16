package uiapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/messages"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Rules lists the built-in rules and the rules of the user policy file, and
// locates that file.
func (b *Backend) Rules(ctx context.Context) (uiapi.RuleList, error) {
	out := uiapi.RuleList{Rules: []uiapi.RuleInfo{}, Packs: []uiapi.PackInfo{}}
	msg := b.msgFor(ctx)
	list, err := policy.ListRules(nil)
	if err != nil {
		return out, uiapi.Fail(uiapi.CodeInternal, "the built-in rules could not be listed")
	}
	hits, err := b.deps.Index.RuleCounts(ctx, b.deps.Now().AddDate(0, 0, -b.cfg.Rules.HitDays).UnixMilli())
	if err != nil {
		return out, b.wrap(err)
	}
	counts := map[string]int{}
	var order []string
	for _, r := range list {
		if counts[r.Pack] == 0 {
			order = append(order, r.Pack)
		}
		counts[r.Pack]++
		out.Rules = append(out.Rules, uiapi.RuleInfo{ID: r.ID, Pack: r.Pack, Verdict: r.Verdict, Summary: ruleText(msg, r.ID, messages.RuleIntent, r.Intent), Source: "builtin", Layer: layerEmbedded, Hits: hits[r.ID], Locked: r.Locked})
	}
	for _, n := range order {
		out.Packs = append(out.Packs, uiapi.PackInfo{Name: n, Source: "builtin", Rules: counts[n]})
	}
	pf, _ := b.PolicyFile(ctx)
	out.Policy = uiapi.PolicyRef{Path: pf.Path, Exists: pf.Exists, Hash: pf.Hash, Pinned: pf.Pinned}
	for _, r := range userRules([]byte(pf.Text)) {
		r.Hits = hits[r.ID]
		out.Rules = append(out.Rules, r)
	}
	if n := len(out.Rules) - len(list); n > 0 {
		out.Packs = append(out.Packs, uiapi.PackInfo{Name: layerUser, Source: layerUser, Rules: n})
	}
	return out, nil
}

// ruleText words one text of a built-in rule in the language of the request. A
// language that does not translate the rule, and English itself, keep the text
// of the policy pack. The user's own rules are never translated.
func ruleText(msg messages.Messages, id, field, english string) string {
	if t, ok := msg.(messages.Translator); ok {
		if s, found := t.Translation(messages.RuleKey(id, field)); found {
			return s
		}
	}
	return english
}

// Layers of a rule.
const (
	layerEmbedded = "embedded"
	layerUser     = "user"
)

// userRules reads the rules of the user policy file. A file that does not
// parse has none, the editor says what is wrong with it.
func userRules(raw []byte) []uiapi.RuleInfo {
	var doc struct {
		Rules []struct {
			ID      string `yaml:"id"`
			Verdict string `yaml:"verdict"`
			Intent  string `yaml:"intent"`
			Reason  string `yaml:"reason"`
		} `yaml:"rules"`
	}
	if yaml.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var out []uiapi.RuleInfo
	for _, r := range doc.Rules {
		if r.ID == "" {
			continue
		}
		summary := r.Intent
		if summary == "" {
			summary = r.Reason
		}
		out = append(out, uiapi.RuleInfo{ID: r.ID, Pack: layerUser, Verdict: r.Verdict, Summary: summary, Source: layerUser, Layer: layerUser})
	}
	return out
}

// PolicyFile reads the user policy file. A missing file is an empty one.
func (b *Backend) PolicyFile(context.Context) (uiapi.PolicyFile, error) {
	p := b.deps.Paths.PolicyFile
	data, err := b.deps.Files.ReadFile(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return uiapi.PolicyFile{Path: p, Hash: hashOf(nil)}, nil
	case err != nil:
		return uiapi.PolicyFile{}, uiapi.Fail(uiapi.CodeUnavailable, "the policy file could not be read")
	}
	return uiapi.PolicyFile{Path: p, Text: string(data), Hash: hashOf(data), Exists: true}, nil
}

// RuleDetail shows one rule and how often it decided.
func (b *Backend) RuleDetail(ctx context.Context, id string) (uiapi.RuleDetail, error) {
	rules, _ := b.Rules(ctx)
	out := uiapi.RuleDetail{Hits: uiapi.RuleHits{PerDay: []uiapi.DayCount{}}}
	found := false
	for _, r := range rules.Rules {
		if r.ID == id {
			out.Rule, found = r, true
		}
	}
	if !found {
		return out, uiapi.Fail(uiapi.CodeNotFound, "no such rule")
	}
	b.describeRule(ctx, b.msgFor(ctx), &out)
	evs, err := b.deps.Index.Activity(ctx, uidata.Filter{Rule: id}, 1)
	if err != nil {
		return out, b.wrap(err)
	}
	out.Hits.Total = evs.Total
	for _, c := range evs.Facets.Verdict {
		switch c.Value {
		case uiapi.VerdictAllow:
			out.Hits.Allow = c.Count
		case uiapi.VerdictAsk:
			out.Hits.Ask = c.Count
		case uiapi.VerdictDeny:
			out.Hits.Deny = c.Count
		}
	}
	if len(evs.Items) > 0 {
		out.Hits.LastSeen = evs.Items[0].Time
	}
	days, err := b.deps.Index.RuleDays(ctx, id)
	out.Hits.PerDay = days
	return out, b.wrap(err)
}

// describeRule adds what a person reads about a rule: the rule as written, why
// it exists and its golden examples. A rule whose text cannot be found keeps
// the summary only.
func (b *Backend) describeRule(ctx context.Context, msg messages.Messages, out *uiapi.RuleDetail) {
	out.Tags, out.Examples = []string{}, uiapi.RuleExamples{Match: []string{}, NotMatch: []string{}}
	var doc policy.RuleDoc
	var err error
	if out.Rule.Layer == layerUser {
		pf, _ := b.PolicyFile(ctx)
		doc, err = policy.RuleDocFrom([]byte(pf.Text), out.Rule.ID)
	} else {
		doc, err = policy.BuiltinRuleDoc(out.Rule.ID)
	}
	if err != nil {
		return
	}
	out.YAML, out.Reason = doc.YAML, doc.Reason
	if out.Rule.Layer == layerEmbedded {
		out.Reason = ruleText(msg, out.Rule.ID, messages.RuleReason, doc.Reason)
	}
	out.Examples = uiapi.RuleExamples{Match: nonNil(doc.Examples.Match), NotMatch: nonNil(doc.Examples.NotMatch)}
	out.Tags = append(out.Tags, out.Rule.Pack)
	if doc.Blast != "" {
		out.Tags = append(out.Tags, strings.ReplaceAll(doc.Blast, "_", " "))
	}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// withDraft runs f with a private ZASLON_HOME that holds the draft policy and a
// copy of the user's config, so the real guard judges the draft and nothing of
// the user's files changes.
func (b *Backend) withDraft(text string, f func(env []string, dir string) error) error {
	dir, cleanup, err := b.deps.TempDir(b.cfg.Run.TmpPattern)
	if err != nil {
		return uiapi.Fail(uiapi.CodeUnavailable, "no private directory for the draft")
	}
	defer cleanup()
	if err := b.deps.Files.WriteFile(filepath.Join(dir, b.cfg.Run.TmpPolicyName), []byte(text), b.cfg.PolicyFileMode); err != nil {
		return uiapi.Fail(uiapi.CodeUnavailable, "the draft could not be written")
	}
	if cfg, err := b.deps.Files.ReadFile(filepath.Join(b.deps.Paths.ConfigDir, "config.yml")); err == nil {
		_ = b.deps.Files.WriteFile(filepath.Join(dir, "config.yml"), cfg, b.cfg.PolicyFileMode)
	}
	return f([]string{"ZASLON_HOME=" + dir}, dir)
}

var yamlLine = regexp.MustCompile(`line (\d+)`)

// ValidateRules checks a draft: YAML first for a line number, then the guard
// itself through `zaslon doctor --json` under the draft home.
func (b *Backend) ValidateRules(ctx context.Context, text string) (uiapi.RuleValidation, error) {
	out := uiapi.RuleValidation{Errors: []uiapi.RuleError{}}
	var doc struct {
		Rules []any `yaml:"rules"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		line := 0
		if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		out.Errors = append(out.Errors, uiapi.RuleError{Line: line, Message: strings.TrimPrefix(err.Error(), "yaml: ")})
		return out, nil
	}
	out.Rules = len(doc.Rules)
	err := b.withDraft(text, func(env []string, _ string) error {
		res, err := b.run(ctx, Cmd{Args: []string{"doctor", "--json"}, Env: env})
		if err != nil {
			return err
		}
		for _, c := range b.rewordChecks(b.msgFor(ctx), parseDoctor(res.Stdout)) {
			if strings.HasPrefix(c.ID, "zaslon.policy") && c.Status == "fail" {
				out.Errors = append(out.Errors, uiapi.RuleError{Message: c.Message})
			}
		}
		return nil
	})
	out.OK = err == nil && len(out.Errors) == 0
	return out, err
}

// TryRule judges one command under the draft and under the current rules.
func (b *Backend) TryRule(ctx context.Context, in uiapi.RuleTryRequest) (uiapi.RuleTry, error) {
	out := uiapi.RuleTry{Layers: []uiapi.Layer{}}
	args := func(taint string) []string {
		a := []string{"explain", "--json", "--taint", orDefault(taint, b.cfg.Run.DefaultTaint)}
		if in.Cwd != "" {
			a = append(a, "--cwd", in.Cwd)
		}
		// "--" keeps a command that starts with a dash from being read as a flag
		// of explain, which would judge another call than the one typed.
		return append(a, "--", in.Command)
	}
	var cur, draft explainDoc
	if err := b.explain(ctx, nil, args(in.Taint), &cur); err != nil {
		return out, err
	}
	err := b.withDraft(in.Text, func(env []string, _ string) error { return b.explain(ctx, env, args(in.Taint), &draft) })
	if err != nil {
		return out, err
	}
	out.Verdict, out.Rule, out.Reason, out.Message = draft.Verdict, draft.Rule, draft.Reason, draft.Message
	out.CurrentVerdict, out.CurrentRule = cur.Verdict, cur.Rule
	out.Changed = cur.Verdict != draft.Verdict || cur.Rule != draft.Rule
	out.Layers = []uiapi.Layer{
		{Name: "current rules", Verdict: cur.Verdict, Rule: cur.Rule, Decided: !out.Changed},
		{Name: "with draft", Verdict: draft.Verdict, Rule: draft.Rule, Decided: true},
	}
	return out, nil
}

// Judgement is the answer of `zaslon explain --json`.
type Judgement struct {
	Verdict string
	Rule    string
	Reason  string
	Message string
}

// ExplainRequest is one call to judge under the current rules. Input is the
// whole tool input and is used with Tool; without them Command is a shell
// command of the Bash tool.
type ExplainRequest struct {
	Tool    string
	Command string
	Input   map[string]any
	Cwd     string
	Taint   string
}

// Explain judges one call under the current rules, like `zaslon explain
// --json`. It runs the guard binary, so the verdict is the one the hook gives.
func (b *Backend) Explain(ctx context.Context, in ExplainRequest) (Judgement, error) {
	args := []string{"explain", "--json", "--taint", orDefault(in.Taint, b.cfg.Run.DefaultTaint)}
	if in.Cwd != "" {
		args = append(args, "--cwd", in.Cwd)
	}
	if in.Tool != "" || in.Input != nil {
		raw, err := json.Marshal(in.Input)
		if err != nil || in.Tool == "" || in.Input == nil {
			return Judgement{}, uiapi.Fail(uiapi.CodeBadRequest, "a tool call needs both a tool name and an input object")
		}
		args = append(args, "--tool", in.Tool, "--input-json", string(raw))
	} else {
		if strings.TrimSpace(in.Command) == "" {
			return Judgement{}, uiapi.Fail(uiapi.CodeBadRequest, "there is no command to judge")
		}
		// "--" keeps a command that starts with a dash from being read as a flag.
		args = append(args, "--", in.Command)
	}
	var d explainDoc
	if err := b.explain(ctx, nil, args, &d); err != nil {
		return Judgement{}, err
	}
	return Judgement(d), nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

type explainDoc struct {
	Verdict string `json:"verdict"`
	Rule    string `json:"rule"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func (b *Backend) explain(ctx context.Context, env, args []string, out *explainDoc) error {
	res, err := b.run(ctx, Cmd{Args: args, Env: env})
	if err != nil {
		return err
	}
	return decodeCLI(res, out)
}

// replayDoc is the part of `zaslon replay --format json` the diff needs.
type replayDoc struct {
	Calls    int `json:"calls"`
	Verdicts struct {
		Allow int `json:"allow"`
		Ask   int `json:"ask"`
		Deny  int `json:"deny"`
	} `json:"verdicts"`
	Compare *struct {
		Verdicts struct {
			Allow int `json:"allow"`
			Ask   int `json:"ask"`
			Deny  int `json:"deny"`
		} `json:"verdicts"`
		Changed  int `json:"changed"`
		Examples []struct {
			Shape string `json:"shape"`
			From  string `json:"from"`
			To    string `json:"to"`
			Rule  string `json:"rule"`
		} `json:"examples"`
	} `json:"compare"`
}

// ReplayDiff judges recent sessions under the current rules and the draft.
func (b *Backend) ReplayDiff(ctx context.Context, in uiapi.ReplayDiffRequest) (uiapi.ReplayDiff, error) {
	days := in.SinceDays
	if days <= 0 {
		days = b.cfg.Run.ReplayDefaultDays
	}
	days = min(days, b.cfg.Run.ReplayMaxDays)
	out := uiapi.ReplayDiff{SinceDays: days, Examples: []uiapi.ReplayExample{}}
	err := b.withDraft(in.Text, func(_ []string, dir string) error {
		res, err := b.run(ctx, Cmd{Args: []string{"replay", "--format", "json", "--since", strconv.Itoa(days) + "d", "--compare", dir, "--top", strconv.Itoa(b.cfg.Run.ExamplesMax)}, Env: nil})
		if err != nil {
			return err
		}
		var doc replayDoc
		if err := decodeCLI(res, &doc); err != nil {
			return err
		}
		out.Calls = doc.Calls
		out.Current = uiapi.VerdictCounts{Allow: doc.Verdicts.Allow, Ask: doc.Verdicts.Ask, Deny: doc.Verdicts.Deny}
		out.Draft = out.Current
		if c := doc.Compare; c != nil {
			out.Draft = uiapi.VerdictCounts{Allow: c.Verdicts.Allow, Ask: c.Verdicts.Ask, Deny: c.Verdicts.Deny}
			out.Changed = c.Changed
			for _, e := range c.Examples {
				out.Examples = append(out.Examples, uiapi.ReplayExample{Shape: e.Shape, From: e.From, To: e.To, Rule: e.Rule})
			}
		}
		return nil
	})
	return out, err
}
