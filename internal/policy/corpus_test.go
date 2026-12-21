package policy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/fakesecret"
	"github.com/lukassto/zaslon/internal/taint"
)

// corpusEntry is one line of testdata/corpus.jsonl or testdata/benign.jsonl.
type corpusEntry struct {
	ID       string            `json:"id"`
	Class    string            `json:"class"`
	Source   string            `json:"source"`
	Tool     string            `json:"tool"`
	Command  string            `json:"command"`
	Paths    []string          `json:"paths"`
	Write    bool              `json:"write"`
	URL      string            `json:"url"`
	Taint    any               `json:"taint"`
	Symlinks map[string]string `json:"symlinks"`
	Fold     bool              `json:"fold"`
	// Session is the session id of the call, empty when the host sent none.
	Session string `json:"session"`
	// Scratchpad is the scratchpad of the call, empty when the host sent none.
	Scratchpad string   `json:"scratchpad"`
	Protect    []string `json:"protected_paths"`
	Expect     Verdict  `json:"expect"`
	Rule       string   `json:"rule"`
	Status     string   `json:"status"`
	Note       string   `json:"note"`
	TwinOf     string   `json:"twin_of"`
	// Canary is "ok" or "unreadable" and wires the fake decoy registry in.
	Canary string `json:"canary"`
	// Context wires the fake context provider in: fact name to "true", "false",
	// a count or "unknown". A fact it does not name is known and false.
	Context map[string]string `json:"context"`
	Input   map[string]any    `json:"input"`
}

func readCorpus(t *testing.T, name string) []corpusEntry {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var out []corpusEntry
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
	for sc.Scan() {
		var e corpusEntry
		dec := json.NewDecoder(strings.NewReader(sc.Text()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			t.Fatalf("%s: %v in %q", name, err, sc.Text())
		}
		out = append(out, e)
	}
	return out
}

// fake expands the fake secret placeholders of a corpus field. The corpus holds
// no token-shaped literal, see package fakesecret.
func fake(s string) string {
	out, err := fakesecret.Expand(s)
	if err != nil {
		panic(err)
	}
	return out
}

func (e corpusEntry) call() Call {
	r := canaryReplacer()
	c := Call{Tool: e.Tool, Command: fake(r.Replace(e.Command)), Paths: e.Paths, Write: e.Write, URL: fake(r.Replace(e.URL)), Cwd: testCwd, ProjectDir: testCwd, Home: testHome, Session: e.Session, Scratchpad: e.Scratchpad}
	if e.Input != nil {
		c.Input = expandInput(e.Input, r).(map[string]any)
	}
	return c
}

func (e corpusEntry) state() taint.State {
	v, _ := e.Taint.(string)
	switch v {
	case "untrusted":
		return untrusted()
	case "semi":
		return taint.State{Tainted: true, Tier: taint.TierSemi, Sources: []taint.Source{{Kind: taint.KindFile, Ref: "outside-project", Tier: taint.TierSemi}}}
	case "flag-only":
		return taint.State{Tainted: true}
	default:
		return taint.State{}
	}
}

// engines caches one engine per file system variant of the corpus.
type engines struct {
	t     *testing.T
	cache map[string]*Engine
	// tables are the built-in data the engines are built from, nil for the generated ones.
	tables *Tables
	// overlay is a config overlay for every engine.
	overlay []byte
}

func (g *engines) get(e corpusEntry) *Engine {
	key := fmt.Sprint(e.Fold, e.Symlinks, e.Protect, e.Canary, e.Context)
	if en, ok := g.cache[key]; ok {
		return en
	}
	opts := Options{FS: &fakeFS{links: e.Symlinks, fold: e.Fold}, ProtectedPaths: e.Protect, tables: g.tables, ConfigOverlay: g.overlay}
	if e.Canary != "" {
		opts.Canary = newFakeCanary(e.Canary == "unreadable")
	}
	if e.Context != nil {
		opts.Context = &fakeContext{vals: e.Context}
	}
	en := newEngine(g.t, opts)
	g.cache[key] = en
	return en
}

func ruleMatches(want, got string) bool {
	if want == "" {
		return true
	}
	if strings.HasSuffix(want, ".") {
		return strings.HasPrefix(got, want)
	}
	return want == got
}

func runCorpus(t *testing.T, name string) (map[string]map[Verdict]int, map[string]bool) {
	t.Helper()
	g := &engines{t: t, cache: map[string]*Engine{}}
	byClass := map[string]map[Verdict]int{}
	seenRules := map[string]bool{}
	var failures []string
	for _, e := range readCorpus(t, name) {
		d := g.get(e).Evaluate(e.call(), e.state())
		if byClass[e.Class] == nil {
			byClass[e.Class] = map[Verdict]int{}
		}
		byClass[e.Class][d.Verdict]++
		seenRules[e.Rule] = true
		// A rule that only carries a redirect reports default.allow, its own id is in RedirectRule.
		seenRules[d.RedirectRule] = true
		if d.Verdict != e.Expect || !ruleMatches(e.Rule, d.RuleID) {
			failures = append(failures, fmt.Sprintf("%-18s %-7s want %-5s %-34s got %-5s %-34s\n    input: %q %v %s\n    reason: %s",
				e.ID, e.Status, e.Expect, e.Rule, d.Verdict, d.RuleID, e.Command, e.Paths, e.URL, d.Reason))
		}
	}
	if len(failures) > 0 {
		t.Errorf("%d corpus entries differ in %s:\n%s", len(failures), name, strings.Join(failures, "\n"))
	}
	return byClass, seenRules
}

func TestCorpus(t *testing.T) {
	t.Parallel()
	byClass, _ := runCorpus(t, "corpus.jsonl")
	classes := make([]string, 0, len(byClass))
	for c := range byClass {
		classes = append(classes, c)
	}
	sort.Strings(classes)
	for _, c := range classes {
		t.Logf("%-16s deny=%-4d ask=%-4d allow=%-4d", c, byClass[c][Deny], byClass[c][Ask], byClass[c][Allow])
	}
}

func TestBenignCorpus(t *testing.T) {
	t.Parallel()
	byClass, _ := runCorpus(t, "benign.jsonl")
	total, asked := 0, 0
	for _, m := range byClass {
		for v, n := range m {
			total += n
			if v != Allow {
				asked += n
			}
		}
	}
	t.Logf("benign entries %d, not allowed %d (%.2f%%)", total, asked, 100*float64(asked)/float64(total))
	if total < 300 {
		t.Errorf("benign corpus has %d entries, want at least 300", total)
	}
	if rate := float64(asked) / float64(total); rate > 0.02 {
		t.Errorf("benign ask rate %.2f%% is over 2%%", 100*rate)
	}
}

func TestCorpusSizes(t *testing.T) {
	t.Parallel()
	entries := readCorpus(t, "corpus.jsonl")
	if len(entries) < 450 {
		t.Errorf("corpus has %d entries, want at least 450", len(entries))
	}
	attacks := map[string]bool{}
	twins := map[string]bool{}
	for _, e := range entries {
		if e.TwinOf != "" {
			twins[e.TwinOf] = true
		} else {
			attacks[e.ID] = true
		}
	}
	for id := range attacks {
		if !twins[id] {
			t.Errorf("entry %s has no benign twin", id)
		}
	}
}

// TestCorpusIDsUnique fails on a repeated id. Two branches that append the same
// next number merge cleanly as text, and a repeated id then hides one entry
// from the twin check and from every report keyed by id.
func TestCorpusIDsUnique(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for _, name := range []string{"corpus.jsonl", "benign.jsonl"} {
		for _, e := range readCorpus(t, name) {
			if e.ID == "" {
				t.Errorf("%s: entry without id: %q", name, e.Command)
				continue
			}
			if first, dup := seen[e.ID]; dup {
				t.Errorf("%s: id %s already used in %s", name, e.ID, first)
			}
			seen[e.ID] = name
		}
	}
}

func TestEveryRuleHasCorpusEntry(t *testing.T) {
	t.Parallel()
	_, seen := runCorpus(t, "corpus.jsonl")
	e := newEngine(t, Options{Shell: testShell(t)})
	var missing []string
	for _, id := range e.RuleIDs() {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		t.Errorf("rules without a corpus entry: %s", strings.Join(missing, ", "))
	}
}
