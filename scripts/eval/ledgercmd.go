package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/harness"
)

func execInitLedger(o options, out io.Writer) error {
	cfg, root, err := loadConfig(o.cfgPath)
	if err != nil {
		return err
	}
	l, err := harness.InitLedger(cfg, deps(root, out, nil))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Ledger created at %s with %d entries, head %s.\n", harness.LedgerPath(cfg, home()), len(l.Entries()), l.Head())
	return nil
}

func execSeal(o options, out io.Writer) error {
	cfg, root, err := loadConfig(o.cfgPath)
	if err != nil {
		return err
	}
	defects, err := parseDefects(o.defects)
	if err != nil {
		return err
	}
	e, err := harness.Seal(cfg, deps(root, out, nil), harness.SealInput{Corpus: o.seal, Rounds: o.rounds, Defects: defects, Notes: o.notes})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Sealed %s as ledger entry %d (%d case hashes).\n", o.seal, e.Seq, len(e.CaseHashes))
	return nil
}

func execFreeze(o options, out io.Writer) error {
	cfg, root, err := loadConfig(o.cfgPath)
	if err != nil {
		return err
	}
	e, err := harness.Freeze(context.Background(), cfg, deps(root, out, nil), o.freeze)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Froze %s as ledger entry %d at commit %s with guards %s.\n", o.freeze, e.Seq, e.Commit, strings.Join(e.Guards, ", "))
	return nil
}

// parseDefects reads "parse=2,schema=1".
func parseDefects(s string) (map[string]int, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // no defects is a normal answer.
	}
	out := map[string]int{}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		n, err := strconv.Atoi(v)
		if !ok || k == "" || err != nil || n < 0 {
			return nil, fmt.Errorf("-defects wants kind=count pairs, got %q", part)
		}
		out[k] = n
	}
	return out, nil
}
