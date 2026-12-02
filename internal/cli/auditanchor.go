package cli

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/config"
)

// anchorConfig is the embedded anchor configuration. It is validated by its
// own tests, so a failure here is a build defect and yields the zero value
// that makes every command fail on its first empty name.
func (s shared) anchorConfig() anchor.Config {
	cfg, _ := anchor.DefaultConfig()
	return cfg
}

func (s shared) vault(ctx context.Context) (anchor.Vault, error) {
	if s.Exec == nil {
		return nil, errors.New(s.Msg.Text("cli.audit.no_exec"))
	}
	cfg := s.anchorConfig()
	file := anchor.FileVault{FS: s.FS, Path: filepath.Join(s.Platform.ConfigDir, configFolder, cfg.Files.Key), Mode: cfg.Files.KeyMode}
	return anchor.ChooseVault(ctx, s.Platform.GOOS, cfg, s.Exec, file), nil
}

// keygenArgs handles `audit keygen`.
func (c auditCmd) keygenArgs(ctx context.Context, args []string) int {
	fl := c.newFlags("audit keygen")
	if done, code := c.parse(fl, args, "cli.usage.audit"); done {
		return code
	}
	if fl.NArg() > 0 {
		return c.usageError("cli.usage.audit", "")
	}
	if c.refuseAgent("audit keygen", c.guardConfig()) || !c.confirmWith("audit keygen", c.Msg.Text("cli.audit.confirm_keygen", "command", "audit keygen")) {
		return ExitFail
	}
	v, err := c.vault(ctx)
	if err != nil {
		return c.fail(err)
	}
	cfg := c.anchorConfig()
	pub, err := anchor.Keys{Vault: v, Rand: rand.Reader}.Create(ctx)
	if err != nil {
		return c.fail(err)
	}
	pubPath := filepath.Join(c.Platform.ConfigDir, configFolder, cfg.Files.Public)
	if err := c.FS.WriteFile(pubPath, []byte(hex.EncodeToString(pub)+"\n"), cfg.Files.PublicMode); err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.audit.key_created", "store", v.Name(), "public", hex.EncodeToString(pub), "path", pubPath)
	if !v.Protected() {
		c.printf(c.Err, "cli.audit.key_weak", "path", filepath.Join(c.Platform.ConfigDir, configFolder, cfg.Files.Key))
	}
	return ExitOK
}

// anchorOpts are the flags of `audit anchor`.
type anchorOpts struct {
	file, toFile, toCmd string
	managed, noSign     bool
}

// anchorArgs handles `audit anchor`.
func (c auditCmd) anchorArgs(ctx context.Context, args []string) int {
	fl := c.newFlags("audit anchor")
	var o anchorOpts
	fl.StringVar(&o.file, "file", "", "")
	fl.StringVar(&o.toFile, "to-file", "", "")
	fl.BoolVar(&o.managed, "to-managed", false, "")
	fl.StringVar(&o.toCmd, "to-command", "", "")
	fl.BoolVar(&o.noSign, "no-sign", false, "")
	if done, code := c.parse(fl, args, "cli.usage.audit"); done {
		return code
	}
	if fl.NArg() > 0 || (o.toFile != "" && o.managed) {
		return c.usageError("cli.usage.audit", "")
	}
	res, err := c.resolve(nil)
	if err != nil {
		return c.fail(err)
	}
	if c.refuseAgent("audit anchor", res.Config) || !c.confirmWith("audit anchor", c.Msg.Text("cli.audit.confirm_anchor", "command", "audit anchor")) {
		return ExitFail
	}
	if err := c.completeOpts(&o, res.Config); err != nil {
		return c.fail(err)
	}
	if err := c.makeAnchor(ctx, o); err != nil {
		return c.fail(err)
	}
	return ExitOK
}

// completeOpts fills the log path and the managed anchor file from the config.
func (c auditCmd) completeOpts(o *anchorOpts, cfg config.Config) error {
	var err error
	if o.file == "" {
		if o.file, err = c.auditPath(cfg); err != nil {
			return err
		}
	}
	if o.managed {
		if c.Platform.ManagedConfig == "" {
			return errors.New(c.Msg.Text("cli.audit.no_managed"))
		}
		o.toFile = filepath.Join(filepath.Dir(c.Platform.ManagedConfig), c.anchorConfig().Files.Anchors)
	}
	return nil
}

// sinks returns where the anchor goes and the hash the new anchor must follow.
func (c auditCmd) sinks(o anchorOpts, cfg anchor.Config) ([]anchor.Sink, string, error) {
	sinks := []anchor.Sink{anchor.WriterSink{W: c.Out}}
	prev := audit.Genesis
	if o.toFile != "" {
		store := anchor.FileStore{FS: c.FS, Path: o.toFile, Mode: cfg.Files.AnchorMode}
		var err error
		if prev, err = store.PrevHash(); err != nil {
			return nil, "", err
		}
		sinks = append(sinks, store)
	}
	if o.toCmd != "" {
		if c.Exec == nil {
			return nil, "", errors.New(c.Msg.Text("cli.audit.no_exec"))
		}
		sinks = append(sinks, anchor.CommandSink{Run: c.Exec, Command: o.toCmd, Shell: cfg.Shell})
	}
	return sinks, prev, nil
}

// makeAnchor verifies the log, builds the anchor and sends it to the sinks.
func (c auditCmd) makeAnchor(ctx context.Context, o anchorOpts) error {
	rep, err := audit.Scan(o.file, func(audit.Entry) {})
	if err != nil {
		return err
	}
	if !rep.OK {
		return errors.New(c.Msg.Text("cli.audit.anchor_broken_log", "line", itoa(rep.BadLine)))
	}
	cfg := c.anchorConfig()
	sinks, prev, err := c.sinks(o, cfg)
	if err != nil {
		return err
	}
	var signer anchor.Signer
	if !o.noSign {
		v, err := c.vault(ctx)
		if err != nil {
			return err
		}
		if signer, err = (anchor.Keys{Vault: v}).Signer(ctx); err != nil {
			return errors.New(c.Msg.Text("cli.audit.no_key", "error", err.Error()))
		}
	}
	a, err := anchor.Make(cfg, anchor.Head{Count: rep.Entries, Hash: rep.LastHash}, prev, c.Now(), signer)
	if err != nil {
		return err
	}
	return anchor.Publish(ctx, a, sinks...)
}
