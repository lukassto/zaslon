package uiapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uidata"
)

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Rules lists the built-in rules and locates the user policy file.
func (b *Backend) Rules(ctx context.Context) (uiapi.RuleList, error) {
	out := uiapi.RuleList{Rules: []uiapi.RuleInfo{}, Packs: []uiapi.PackInfo{}}
	list, err := policy.ListRules(nil)
	if err != nil {
		return out, uiapi.Fail(uiapi.CodeInternal, "the built-in rules could not be listed")
	}
	counts := map[string]int{}
	var order []string
	for _, r := range list {
		if counts[r.Pack] == 0 {
			order = append(order, r.Pack)
		}
		counts[r.Pack]++
		out.Rules = append(out.Rules, uiapi.RuleInfo{ID: r.ID, Pack: r.Pack, Verdict: r.Verdict, Summary: r.Intent, Source: "builtin"})
	}
	for _, n := range order {
		out.Packs = append(out.Packs, uiapi.PackInfo{Name: n, Source: "builtin", Rules: counts[n]})
	}
	pf, _ := b.PolicyFile(ctx)
	out.Policy = uiapi.PolicyRef{Path: pf.Path, Exists: pf.Exists, Hash: pf.Hash, Pinned: pf.Pinned}
	return out, nil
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
		for _, c := range parseDoctor(res.Stdout) {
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
		return append(a, in.Command)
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
