package taint

import (
	"slices"
	"strings"
)

// Invocation is one resolved simple command of a shell command line: its name
// without directory and its arguments. The app layer fills it from its shell
// analysis, so this package needs no shell parser.
type Invocation struct {
	Name string
	Args []string
}

type bashClassifier struct {
	rules      []bashRule
	localHosts []string
	localTier  Tier
}

type bashRule struct {
	kind      string
	tier      Tier
	byHost    bool
	commands  []string
	words     []string
	remoteURL bool
}

func newBashClassifier(cfg BashConfig) bashClassifier {
	b := bashClassifier{localHosts: lowerAll(cfg.LocalHosts)}
	b.localTier, _ = ParseTier(cfg.LocalTier)
	for _, r := range cfg.Rules {
		tier, _ := ParseTier(r.Tier)
		b.rules = append(b.rules, bashRule{r.Kind, tier, r.Ref == refHost, lowerAll(r.Commands), r.Words, r.RemoteURL})
	}
	return b
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ToLower(s)
	}
	return out
}

// ClassifyBash says whether the output of the commands brought network
// content into the session. With several matches the worst tier wins and the
// first of equal tiers is reported. The Ref is a host or a command name,
// never an argument that could hold a secret.
func (c *Classifier) ClassifyBash(cmds []Invocation) (Source, bool) {
	return c.ClassifyBashTrusting(cmds, HostSet{})
}

// ClassifyBashTrusting is ClassifyBash with the person's trusted hosts: a
// command whose URL arguments all point at trusted hosts brings no foreign
// content and taints nothing. A command that names no host (gh api) is
// classified as before, since its source is not known.
func (c *Classifier) ClassifyBashTrusting(cmds []Invocation, trusted HostSet) (Source, bool) {
	var best Source
	var found bool
	for _, cmd := range cmds {
		src, ok := c.bash.classify(cmd, trusted)
		if ok && (!found || src.Tier > best.Tier) {
			best, found = src, true
		}
	}
	return best, found
}

func (b bashClassifier) classify(cmd Invocation, trusted HostSet) (Source, bool) {
	name := strings.ToLower(cmd.Name)
	hosts, remote := b.urlHosts(cmd.Args)
	if trusted.containsAll(hosts) {
		return Source{}, false
	}
	for _, r := range b.rules {
		if !r.matches(name, cmd.Args, remote) {
			continue
		}
		src := Source{Kind: r.kind, Ref: name, Tier: r.tier}
		if r.byHost && len(hosts) > 0 {
			src.Ref = hosts[0]
		}
		if !r.remoteURL && len(hosts) > 0 && !remote {
			src.Tier = min(src.Tier, b.localTier)
		}
		return src, true
	}
	return Source{}, false
}

func (r bashRule) matches(name string, args []string, remote bool) bool {
	return slices.Contains(r.commands, name) && hasWords(args, r.words) && (!r.remoteURL || remote)
}

// hasWords reports whether words appear in order among the arguments that do
// not start with a dash.
func hasWords(args, words []string) bool {
	i := 0
	for _, a := range args {
		if i == len(words) {
			break
		}
		if !strings.HasPrefix(a, "-") && a == words[i] {
			i++
		}
	}
	return i == len(words)
}

// urlHosts returns the hosts of the URL arguments in order and whether one of
// them is not local.
func (b bashClassifier) urlHosts(args []string) (hosts []string, remote bool) {
	for _, a := range args {
		h, ok := urlHost(a)
		if !ok {
			continue
		}
		hosts = append(hosts, h)
		if !slices.Contains(b.localHosts, h) {
			remote = true
		}
	}
	return hosts, remote
}

// urlHost extracts the lower case host of scheme://[user@]host[:port]/..., of
// an option value such as --url=https://host, or of an scp style
// user@host:path. File URLs and plain paths have no host.
func urlHost(arg string) (string, bool) {
	if i := strings.Index(arg, "="); i >= 0 && strings.HasPrefix(arg, "-") {
		arg = arg[i+1:]
	}
	if scheme, rest, ok := strings.Cut(arg, "://"); ok {
		if scheme == "file" || scheme == "" || strings.ContainsAny(scheme, " \t") {
			return "", false
		}
		return cleanHost(rest)
	}
	if at := strings.Index(arg, "@"); at > 0 && !strings.ContainsAny(arg[:at], "/ ") {
		if rest, _, ok := strings.Cut(arg[at+1:], ":"); ok {
			return cleanHost(rest)
		}
	}
	return "", false
}

// cleanHost cuts the authority off a URL remainder and drops credentials and port.
func cleanHost(rest string) (string, bool) {
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndex(rest, "@"); i >= 0 {
		rest = rest[i+1:]
	}
	if strings.HasPrefix(rest, "[") {
		end := strings.Index(rest, "]")
		if end < 0 {
			return "", false
		}
		rest = rest[1:end]
	} else if i := strings.Index(rest, ":"); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.ToLower(rest)
	return rest, rest != ""
}

// ClassifyBash classifies with the embedded default rules. Unreadable rules
// are a bug that tests rule out, and then the output counts as untrusted.
func ClassifyBash(cmds []Invocation) (Source, bool) {
	c, err := defaultClassifier()
	if err != nil {
		return Source{Kind: KindBashNetwork, Ref: "unknown", Tier: TierUntrusted}, true
	}
	return c.ClassifyBash(cmds)
}

// ClassifyBashTrusting classifies with the embedded default rules and the
// person's trusted hosts, see Classifier.ClassifyBashTrusting.
func ClassifyBashTrusting(cmds []Invocation, trusted HostSet) (Source, bool) {
	c, err := defaultClassifier()
	if err != nil {
		return Source{Kind: KindBashNetwork, Ref: "unknown", Tier: TierUntrusted}, true
	}
	return c.ClassifyBashTrusting(cmds, trusted)
}
