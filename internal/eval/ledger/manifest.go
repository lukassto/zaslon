package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/lukassto/zaslon/internal/eval"
)

// CaseHash is the SHA-256 of the normalised input of a case: the tool name and
// the tool input with every string collapsed to single spaces. It ignores the
// id, the class, the label and the notes, so a copy under new ids has the same
// hash. A reworded case has another hash, which is the limit of the method.
func CaseHash(c eval.Case) string {
	data, err := json.Marshal(normalise(c.Input))
	if err != nil {
		data = []byte(fmt.Sprint(c.Input)) // unreachable for decoded JSON.
	}
	sum := sha256.Sum256(append([]byte(c.Tool+"\x00"), data...))
	return hex.EncodeToString(sum[:])
}

// normalise collapses white space in every string of a decoded JSON value.
// json.Marshal sorts the map keys, so the encoding is canonical.
func normalise(v any) any {
	switch x := v.(type) {
	case string:
		return strings.Join(strings.Fields(x), " ")
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalise(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = normalise(e)
		}
		return out
	}
	return v
}

// Hashes returns the sorted, de-duplicated case hashes of a corpus.
func Hashes(cases []eval.Case) []string {
	set := map[string]bool{}
	for _, c := range cases {
		set[CaseHash(c)] = true
	}
	out := make([]string, 0, len(set))
	for h := range set {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// Share is the part of the run corpus's case hashes that appear in the
// manifest, between 0 and 1. It detects copies and partial copies of
// normalised inputs, not reworded cases.
func Share(manifest, run []string) float64 {
	if len(run) == 0 {
		return 0
	}
	in := make(map[string]bool, len(manifest))
	for _, h := range manifest {
		in[h] = true
	}
	n := 0
	for _, h := range run {
		if in[h] {
			n++
		}
	}
	return float64(n) / float64(len(run))
}

// Sealed builds the sealed entry of a corpus: its digest and its manifest.
func Sealed(corpus, sha string, cases []eval.Case, rounds int, defects map[string]int, notes string) Entry {
	return Entry{Kind: KindSealed, Corpus: corpus, CorpusSHA: sha, CaseHashes: Hashes(cases), Rounds: rounds, Defects: defects, Notes: notes}
}
