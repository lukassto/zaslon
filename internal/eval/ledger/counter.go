package ledger

import (
	"encoding/json"
	"fmt"
)

// counterFile is the layout of eval/results/heldout-runs.json, the counter
// that lived inside the tree before the ledger. It is kept for history and no
// longer written.
type counterFile struct {
	Schema  int `json:"schema"`
	Entries []struct {
		SHA256 string `json:"sha256"`
		Commit string `json:"commit"`
		Runs   int    `json:"runs"`
	} `json:"entries"`
}

// ImportCounter turns the entries of the old counter into import entries. The
// counter knows no corpus name, only the file digest.
func ImportCounter(data []byte) ([]Entry, error) {
	var c counterFile
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("counter file is corrupt: %w", err)
	}
	out := make([]Entry, 0, len(c.Entries))
	for _, e := range c.Entries {
		out = append(out, Entry{Kind: KindImport, CorpusSHA: e.SHA256, Commit: e.Commit, Runs: e.Runs, Notes: "imported from the counter file"})
	}
	return out, nil
}
