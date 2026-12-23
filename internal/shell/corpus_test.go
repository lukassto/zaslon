package shell

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// corpusEntry is one line of testdata/corpus.jsonl. It states what the shell
// layer must find, not what the final policy verdict is. Fields that are left
// out are not checked, except the three booleans, which default to false and
// are always checked.
type corpusEntry struct {
	ID      string `json:"id"`
	Class   string `json:"class"`
	Payload string `json:"payload"`
	// Names are the command names in order, "" for an unresolved command word.
	Names *[]string `json:"names"`
	// Pipes are the command names per pipeline.
	Pipes       [][]string `json:"pipes"`
	Dynamic     bool       `json:"dynamic"`
	DynArgs     bool       `json:"dynargs"`
	Unparseable bool       `json:"unparseable"`
	Reason      *string    `json:"reason"`
	Status      string     `json:"status"`
	Twin        string     `json:"twin"`
	Note        string     `json:"note"`
}

func loadCorpus(t *testing.T) []corpusEntry {
	t.Helper()
	f, err := os.Open("testdata/corpus.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []corpusEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e corpusEntry
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			t.Fatalf("corpus line %d: %v", n, err)
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// isBareAssign reports whether c stands for a statement that only assigns
// variables (X=1;): a null command with assignments and nothing else.
func isBareAssign(c Command) bool {
	return c.Name == ":" && len(c.Assigns) > 0 && len(c.Redirects) == 0 && len(c.Args) == 0
}

// realCommands drops the null commands that stand for bare assignments.
func realCommands(a Analysis) []Command {
	out := make([]Command, 0, len(a.Commands))
	for _, c := range a.Commands {
		if !isBareAssign(c) {
			out = append(out, c)
		}
	}
	return out
}

func commandNames(a Analysis) []string {
	cmds := realCommands(a)
	names := make([]string, 0, len(cmds))
	for _, c := range cmds {
		names = append(names, c.Name)
	}
	return names
}

func TestCorpus(t *testing.T) {
	entries := loadCorpus(t)
	if len(entries) < 120 {
		t.Fatalf("the corpus has %d entries, want at least 120", len(entries))
	}
	ids := map[string]bool{}
	for _, e := range entries {
		if e.ID == "" || e.Class == "" {
			t.Fatalf("entry %+v needs an id and a class", e)
		}
		if ids[e.ID] {
			t.Fatalf("duplicate corpus id %s", e.ID)
		}
		ids[e.ID] = true
	}
	for _, e := range entries {
		if e.Twin != "" && !ids[e.Twin] {
			t.Errorf("%s names the unknown twin %s", e.ID, e.Twin)
		}
		if e.Status != "" && e.Status != "known_gap" {
			t.Errorf("%s has the unknown status %q", e.ID, e.Status)
		}
		t.Run(e.ID, func(t *testing.T) {
			a := analyze(e.Payload)
			checkInvariants(t, e.Payload, a)
			if e.Names != nil {
				got := commandNames(a)
				if len(got) == 0 && len(*e.Names) == 0 {
					got = *e.Names
				}
				if !reflect.DeepEqual(got, *e.Names) {
					t.Errorf("names = %q, want %q", got, *e.Names)
				}
			}
			if e.Pipes != nil {
				got := make([][]string, 0, len(a.Pipelines))
				for _, p := range a.Pipelines {
					names := make([]string, 0, len(p))
					for _, idx := range p {
						names = append(names, a.Commands[idx].Name)
					}
					got = append(got, names)
				}
				if !reflect.DeepEqual(got, e.Pipes) {
					t.Errorf("pipelines = %q, want %q", got, e.Pipes)
				}
			}
			if a.Dynamic != e.Dynamic {
				t.Errorf("dynamic = %v, want %v (notes %q)", a.Dynamic, e.Dynamic, a.Notes)
			}
			if a.Unparseable != e.Unparseable {
				t.Errorf("unparseable = %v, want %v", a.Unparseable, e.Unparseable)
			}
			dynArgs := false
			for _, c := range a.Commands {
				dynArgs = dynArgs || len(c.DynamicArgs) > 0
			}
			if dynArgs != e.DynArgs {
				t.Errorf("dynamic args = %v, want %v", dynArgs, e.DynArgs)
			}
			if e.Reason != nil && a.Reason != *e.Reason {
				t.Errorf("reason = %q, want %q", a.Reason, *e.Reason)
			}
		})
	}
}

// TestCorpusIDsUnique fails on a repeated id, see the policy corpus test of
// the same name.
func TestCorpusIDsUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range loadCorpus(t) {
		if seen[e.ID] {
			t.Errorf("id %s is used twice", e.ID)
		}
		seen[e.ID] = true
	}
}
