package spec

import (
	"testing"

	"github.com/lukassto/zaslon/internal/secrets/data"
)

func mustLimits(t *testing.T) Limits {
	t.Helper()
	l, err := LoadLimits(data.FS())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestLimitsValidation(t *testing.T) {
	mutations := map[string]func(*Limits){
		"zero chunk":              func(l *Limits) { l.ChunkSize = 0 },
		"overlap not below chunk": func(l *Limits) { l.ChunkOverlap = l.ChunkSize },
		"priority order":          func(l *Limits) { l.Priorities.Context = l.Priorities.Specific },
		"empty placeholder":       func(l *Limits) { l.Placeholder.Prefix = "" },
		"blank in placeholder":    func(l *Limits) { l.Placeholder.Suffix = " ]" },
		"placeholder contained":   func(l *Limits) { l.Placeholder.Suffix = l.Placeholder.Prefix },
		"bad system id":           func(l *Limits) { l.SystemRules.Oversize = "Bad Id" },
		"duplicate system id":     func(l *Limits) { l.SystemRules.ScanLimit = l.SystemRules.Oversize },
		"bad unavailable":         func(l *Limits) { l.Unavailable.Why = "" },
		"repeat min above max":    func(l *Limits) { l.Repeat.MinLen = l.Repeat.MaxLen + 1 },
		"unknown skip key":        func(l *Limits) { l.Repeat.Skip = []string{"nope"} },
		"pem empty guard":         func(l *Limits) { l.Scanners.PEM.Guard = "" },
		"pem no suffixes":         func(l *Limits) { l.Scanners.PEM.LabelSuffixes = nil },
		"env no guard":            func(l *Limits) { l.Scanners.Env.Guard = "" },
		"env dump range":          func(l *Limits) { l.Scanners.Env.Dump.MaxLen = 1 },
		"kube empty pattern":      func(l *Limits) { l.Scanners.Kubernetes.KindPattern = "" },
		"kube no max":             func(l *Limits) { l.Scanners.Kubernetes.MaxMatches = 0 },
		"docker empty":            func(l *Limits) { l.Scanners.Docker.Key = "" },
		"terraform empty":         func(l *Limits) { l.Scanners.Terraform.ValueKey = "" },
		"terraform no pattern":    func(l *Limits) { l.Scanners.Terraform.SensitivePattern = "" },
		"json no max":             func(l *Limits) { l.Scanners.JSON.MaxValue = 0 },
	}
	for name, mutate := range mutations {
		l := mustLimits(t)
		mutate(&l)
		if err := l.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	good := mustLimits(t)
	if err := good.CheckPatterns(); err != nil {
		t.Fatal(err)
	}
	good.Scanners.Terraform.SensitivePattern = "("
	if err := good.CheckPatterns(); err == nil {
		t.Fatal("a pattern that does not compile was accepted")
	}
	if _, ok := good.SystemRules.Lookup("scan_limit"); !ok {
		t.Fatal("lookup of a known key failed")
	}
}

func TestNamesValidation(t *testing.T) {
	mutations := map[string]func(*Names){
		"upper case segment": func(n *Names) { n.Segments.Token = []string{"Secret"} },
		"empty list":         func(n *Names) { n.BenignSuffixes = nil },
		"pair of three":      func(n *Names) { n.Pairs = [][]string{{"a", "b", "c"}} },
		"zero lead":          func(n *Names) { n.Post.MaxNameLead = 0 },
		"no digits":          func(n *Names) { n.Values.Digits = "" },
		"zero token length":  func(n *Names) { n.Values.Token.MinLen = 0 },
	}
	for name, mutate := range mutations {
		n, err := LoadNames(data.FS())
		if err != nil {
			t.Fatal(err)
		}
		mutate(&n)
		if err := n.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRulesValidation(t *testing.T) {
	mutations := map[string]func(*GenRules, *ExtraRules){
		"no source":         func(g *GenRules, _ *ExtraRules) { g.Source = "" },
		"bad exclusion":     func(g *GenRules, _ *ExtraRules) { g.Excluded = append(g.Excluded, Exclusion{}) },
		"bad global target": func(g *GenRules, _ *ExtraRules) { g.GlobalAllow.Target = "file" },
		"bad digest":        func(g *GenRules, _ *ExtraRules) { g.GlobalAllow.SecretSHA256 = []string{"zz"} },
		"upper stopword":    func(g *GenRules, _ *ExtraRules) { g.GlobalAllow.Stopwords = []string{"ABC"} },
		"duplicate across":  func(g *GenRules, e *ExtraRules) { e.Rules[0].ID = g.Rules[0].ID },
		"no pattern":        func(_ *GenRules, e *ExtraRules) { e.Rules[0].Pattern = "" },
		"negative entropy":  func(_ *GenRules, e *ExtraRules) { e.Rules[0].Entropy = -1 },
		"upper keyword":     func(_ *GenRules, e *ExtraRules) { e.Rules[0].Keywords = []string{"AB"} },
		"seeded unanchored": func(_ *GenRules, e *ExtraRules) { e.Rules[0].Seeded = true; e.Rules[0].Pattern = "x" },
		"unknown priority":  func(_ *GenRules, e *ExtraRules) { e.Rules[0].Prio = "high" },
		"unknown post":      func(_ *GenRules, e *ExtraRules) { e.Rules[0].Post = "nope" },
		"allow bad target":  func(_ *GenRules, e *ExtraRules) { e.Rules[0].Allow = []Allow{{Target: "x"}} },
	}
	for name, mutate := range mutations {
		g, e, err := LoadRules(data.FS())
		if err != nil {
			t.Fatal(err)
		}
		mutate(&g, &e)
		if err := ValidateRules(&g, &e); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	g, e, err := LoadRules(data.FS())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckPatterns(append(g.Rules, e.Rules...), &g.GlobalAllow); err != nil {
		t.Fatal(err)
	}
	broken := []Rule{{ID: "x", Pattern: "(", Allow: []Allow{{Regexes: []string{"["}}}}}
	if err := CheckPatterns(broken, &Allow{Regexes: []string{"("}}); err == nil {
		t.Fatal("patterns that do not compile were accepted")
	}
}

func TestPathsValidation(t *testing.T) {
	mutations := map[string]func(*Paths){
		"zero length":       func(p *Paths) { p.MaxPathLen = 0 },
		"bad too long":      func(p *Paths) { p.TooLong.Rule = "" },
		"no glob suffix":    func(p *Paths) { p.GlobSuffix = "" },
		"lower env name":    func(p *Paths) { p.EnvPaths = map[string]string{"home": "~"} },
		"env without tilde": func(p *Paths) { p.EnvPaths = map[string]string{"HOME": "/x"} },
		"duplicate entry":   func(p *Paths) { p.Entries = append(p.Entries, p.Entries[0]) },
		"rootless pattern":  func(p *Paths) { p.Entries[0].Patterns = []string{"x/y"} },
		"backslash":         func(p *Paths) { p.Entries[0].Patterns = []string{`~/a\b`} },
		"double slash":      func(p *Paths) { p.Entries[0].Except = []string{"~//a"} },
		"incomplete entry":  func(p *Paths) { p.Entries[0].Why = "" },
		"no entries":        func(p *Paths) { p.Entries = nil },
	}
	for name, mutate := range mutations {
		p, err := LoadPaths(data.FS())
		if err != nil {
			t.Fatal(err)
		}
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCommandsValidation(t *testing.T) {
	zero, neg := 0, -1
	mutations := map[string]func(*Commands){
		"upper name":        func(c *Commands) { c.Commands[0].Names = []string{"Env"} },
		"duplicate name":    func(c *Commands) { c.Commands[1].Names = c.Commands[0].Names },
		"no rules":          func(c *Commands) { c.Commands[0].Rules = nil },
		"unknown verdict":   func(c *Commands) { c.Commands[0].Rules[0].Verdict = "maybe" },
		"match without why": func(c *Commands) { c.Commands[0].Rules[0].Why = "" },
		"allow with rule": func(c *Commands) {
			c.Commands[0].Rules[0].Verdict = VerdictAllow
			c.Commands[0].Rules[0].Rule = "x"
		},
		"no operator":    func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{} },
		"two operators":  func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{Words: []string{"a"}, Flags: []string{"-a"}} },
		"upper operand":  func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{Words: []string{"A"}} },
		"negative count": func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{WordCount: &neg} },
		"long letter":    func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{WordLettersWith: "ab"} },
		"nested bad":     func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{Not: &Cond{}} },
		"nested all bad": func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{All: []Cond{{}}} },
		"nested any bad": func(c *Commands) { c.Commands[0].Rules[0].When = &Cond{Any: []Cond{{ArgCount: &zero}, {}}} },
	}
	for name, mutate := range mutations {
		c, err := LoadCommands(data.FS())
		if err != nil {
			t.Fatal(err)
		}
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
