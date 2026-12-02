package cli

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/auth"
)

// authService wires the possession factor: its parameters, its state file and
// the vault for the TOTP secret, picked like the audit signing key with the
// service and account names of the auth configuration.
func (s shared) authService(ctx context.Context) (auth.Service, error) {
	cfg, err := auth.DefaultConfig()
	if err != nil {
		return auth.Service{}, err
	}
	if s.Platform.ConfigDir == "" {
		return auth.Service{}, errors.New(s.Msg.Text("cli.auth.no_config_dir"))
	}
	dir := filepath.Join(s.Platform.ConfigDir, configFolder)
	file := anchor.FileVault{FS: s.FS, Path: filepath.Join(dir, cfg.Files.Secret), Mode: cfg.Files.Mode}
	var vault auth.Vault = file
	if s.Exec != nil {
		ac := s.anchorConfig()
		ac.Keychain.Service, ac.Keychain.Account = cfg.Keychain.Service, cfg.Keychain.Account
		ac.Keychain.SecurityTool, ac.Keychain.SecretTool = cfg.Keychain.SecurityTool, cfg.Keychain.SecretTool
		vault = anchor.ChooseVault(ctx, s.Platform.GOOS, ac, s.Exec, file)
	}
	return auth.Service{
		Cfg:   cfg,
		Store: auth.Store{FS: s.FS, Path: filepath.Join(dir, cfg.Files.State), Mode: cfg.Files.Mode},
		Vault: vault,
		Now:   s.Now,
	}, nil
}

// authRequired says whether the managed file makes the factor mandatory. A
// config that does not load counts as required when a managed file exists,
// because the setting cannot be read and the safe answer is the strict one.
func (s shared) authRequired() bool {
	res, err := s.resolve(nil)
	if err == nil {
		return res.Config.Auth.Required
	}
	if s.Platform.ManagedConfig == "" {
		return false
	}
	_, rerr := s.FS.ReadFile(s.Platform.ManagedConfig)
	return rerr == nil
}

// auditAuth records the outcome of a factor check. The entry holds the command
// and a reason code, never the code that was typed.
func (s shared) auditAuth(command, reason string) {
	sink := s.openAudit(s.guardConfig())
	if sink == nil {
		return
	}
	if err := sink.Append(audit.Entry{Version: 1, Event: "auth", Tool: command, Reason: reason}); err != nil {
		s.printf(s.Err, "cli.hook.warning", "error", s.errText(err))
	}
}

// readSecret reads a line from the terminal without echo.
func (s shared) readSecret(command, prompt string) (string, bool) {
	if s.TtySecret == nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return "", false
	}
	text, err := s.TtySecret(prompt)
	if err != nil {
		s.printf(s.Err, "cli.confirm_need_tty", "command", command)
		return "", false
	}
	return strings.TrimSpace(text), true
}
