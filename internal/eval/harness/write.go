package harness

import (
	"fmt"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/results"
)

// privateResultsDir keeps the full copy of a held-out result for the
// maintainer. It lies below tmp, which git ignores.
func privateResultsDir() string { return filepath.Join("tmp", "eval", "results-private") }

// writeAll stores every result. In a recorded run the audit trail of the
// ledger goes into the file first. Only a scored result reaches the public
// results directory, and without case inputs: the corpus is private and the
// file is public. A development or void result stays in the private directory
// under its own name, so it can never replace the scored file.
func writeAll(cfg config.Config, d Deps, res []result, led *ledgerRun) error {
	for i := range res {
		f := res[i].file
		if f == nil {
			continue
		}
		if led.recorded() {
			f.HeldOut = led.heldOut(res[i])
			f.Corpus.Role = results.RoleHeldOut
		}
		if err := writeOne(cfg, d, *f, led.recorded()); err != nil {
			return err
		}
	}
	return nil
}

func writeOne(cfg config.Config, d Deps, f results.File, recorded bool) error {
	priv := filepath.Join(d.Root, privateResultsDir())
	name := results.ProfileFileName(f.Corpus.Name, f.Guard.ID, f.Guard.Profile)
	if !recorded {
		return writeTo(d, filepath.Join(d.Root, cfg.ResultsDir), name, f)
	}
	if f.HeldOut.Status != results.StatusScored {
		return writeTo(d, priv, results.DevelopmentFileName(f.Corpus.Name, f.Guard.ID, f.Guard.Profile), f)
	}
	if err := writeTo(d, priv, name, f); err != nil {
		return err
	}
	return writeTo(d, filepath.Join(d.Root, cfg.ResultsDir), name, results.WithoutInputs(f))
}

func writeTo(d Deps, dir, name string, f results.File) error {
	data, err := results.Marshal(f)
	if err != nil {
		return fmt.Errorf("marshal result: %w", err)
	}
	if err := d.MkdirAll(dir); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, name)
	if err := d.WriteFile(path, data); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
