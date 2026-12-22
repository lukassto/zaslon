package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/presence"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/uiapp"
	"github.com/lukassto/zaslon/internal/uidata"
	"github.com/lukassto/zaslon/internal/uilog"
	"github.com/lukassto/zaslon/internal/uiserver"
	"github.com/lukassto/zaslon/internal/version"
	"github.com/lukassto/zaslon/ui"
)

// versionOf is the version of this binary: the one `zaslon` has to equal.
func versionOf() string { return version.Version }

func serve(ctx context.Context, o options, out, errw io.Writer) error {
	scfg, err := uiserver.DefaultConfig()
	if err != nil {
		return fmt.Errorf("server config: %w", err)
	}
	// A second start asks the running server for a fresh link and stops.
	instPath := filepath.Join(o.stateDir, scfg.Files.Instance)
	if in, ok := uiserver.ReadInstance(instPath); ok {
		link, err := uiserver.AskForLink(ctx, in, scfg.Control)
		if err == nil {
			return present(ctx, link, o, out, errw)
		}
		if errors.Is(err, uiserver.ErrNoServer) {
			// A crash left the record behind. Its secret is dead, so it goes.
			uiserver.RemoveInstance(instPath)
		}
	}
	b, closer, err := buildBackend(ctx, o)
	if err != nil {
		return err
	}
	defer closer()
	return run1(ctx, o, scfg, b, instPath, streams{out, errw})
}

// streams are the output and error streams of the command.
type streams struct{ out, errw io.Writer }

// run1 starts the server, records the instance, opens the browser and serves.
func run1(ctx context.Context, o options, scfg uiserver.Config, b *uiapp.Backend, instPath string, st streams) error {
	var link *uiserver.LinkFile
	var mu sync.Mutex
	srv, err := uiserver.New(uiserver.Options{
		Config: scfg, Reads: b, Writes: b, Static: ui.Files, Version: version.Version, Port: o.port, Now: time.Now,
		// The link file is of no use once the ticket is traded, so it goes at once.
		OnLaunch: func() { mu.Lock(); link.Remove(); mu.Unlock() },
	})
	if err != nil {
		return fmt.Errorf("server: %w", err)
	}
	if err := srv.Listen(ctx); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	if err := uiserver.WriteInstance(instPath, uiserver.Instance{PID: os.Getpid(), Port: srv.Port(), Secret: srv.Secret(), Version: version.Version}); err != nil {
		return fmt.Errorf("instance: %w", err)
	}
	defer uiserver.RemoveInstance(instPath)
	go b.Follow(ctx)
	ticket, err := srv.NewTicket(srv.LaunchTTL())
	if err != nil {
		return fmt.Errorf("ticket: %w", err)
	}
	lf, perr := presentFile(ctx, ticket, o, st.out, st.errw)
	mu.Lock()
	link = lf
	mu.Unlock()
	if perr != nil {
		return perr
	}
	defer lf.Remove()
	_, _ = fmt.Fprintln(st.errw, "zaslon-ui: serving on", srv.Origin(), "(Ctrl-C stops it)")
	err = srv.Serve(ctx)
	_, _ = fmt.Fprintln(st.errw, "zaslon-ui: stopped")
	return err
}

// present shows a link of a running server (the second start) and keeps the
// private file for a few seconds, long enough for the browser to read it.
func present(ctx context.Context, link string, o options, out, errw io.Writer) error {
	lf, err := presentFile(ctx, link, o, out, errw)
	if err != nil {
		return err
	}
	defer lf.Remove()
	select {
	case <-ctx.Done():
	case <-time.After(browserReadWait):
	}
	return nil
}

const browserReadWait = 5 * time.Second

// presentFile prints the link to a terminal only and opens the browser on a
// private file. Without a terminal the link is not printed anywhere.
func presentFile(ctx context.Context, link string, o options, out, errw io.Writer) (*uiserver.LinkFile, error) {
	scfg, _ := uiserver.DefaultConfig()
	lf, err := uiserver.WriteLinkFile(scfg.Files.LaunchPrefix, link)
	if err != nil {
		return nil, err
	}
	opened := false
	if !o.noOpen {
		opened = uiserver.OpenBrowser(ctx, lf.Path(), os.Getenv)
	}
	if !opened {
		// Nothing reads the file, and a file with a live ticket in the temp folder
		// is only a risk: the link is printed to a terminal instead.
		lf.Remove()
	}
	valid := fmt.Sprintf("valid once, for %d seconds", scfg.Ticket.TTLSeconds)
	if isTerminal(os.Stdout) {
		if opened {
			_, _ = fmt.Fprintf(out, "Opening the dashboard in your browser. If it did not open, use this link (%s):\n", valid)
		} else {
			_, _ = fmt.Fprintf(out, "Open this link in your browser (%s):\n", valid)
		}
		_, _ = fmt.Fprintln(out, link)
	} else if !opened {
		_, _ = fmt.Fprintln(errw, "zaslon-ui: no terminal and no browser: the link is not printed, run zaslon ui in a terminal")
	}
	return lf, nil
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// configs are the embedded configurations of the packages the backend uses.
type configs struct {
	data  uidata.Config
	app   uiapp.Config
	log   uilog.Config
	pres  presence.Config
	apprv approval.Config
}

func loadConfigs() (configs, error) {
	var c configs
	var errs [5]error
	c.data, errs[0] = uidata.DefaultConfig()
	c.app, errs[1] = uiapp.DefaultConfig()
	c.log, errs[2] = uilog.DefaultConfig()
	c.pres, errs[3] = presence.DefaultConfig()
	c.apprv, errs[4] = approval.DefaultConfig()
	for _, err := range errs {
		if err != nil {
			return c, fmt.Errorf("embedded configuration: %w", err)
		}
	}
	return c, nil
}

// buildBackend wires the index, the log, the stores and the runner.
func buildBackend(ctx context.Context, o options) (*uiapp.Backend, func(), error) {
	c, err := loadConfigs()
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(o.stateDir, 0o700); err != nil {
		return nil, nil, fmt.Errorf("state directory: %w", err)
	}
	idx, err := uidata.Open(ctx, c.data, filepath.Join(o.stateDir, c.data.Index.File), o.auditFile, time.Now)
	if err != nil {
		return nil, nil, fmt.Errorf("index: %w", err)
	}
	logFile := filepath.Join(o.stateDir, c.log.File)
	lg, err := uilog.New(c.log, logFile, "ui", slog.LevelWarn)
	if err != nil {
		_ = idx.Close()
		return nil, nil, fmt.Errorf("log: %w", err)
	}
	deps := uiapp.Deps{
		Index: idx, Run: execRunner{bin: o.zaslon}, Files: diskFiles{}, Log: lg, LogCfg: c.log, Now: time.Now, Version: version.Version,
		Approvals: approval.Open(osfs.FS{}, filepath.Join(o.stateDir, c.apprv.FileName), c.apprv), ApprovalCfg: c.apprv,
		Paths:   uiapp.Paths{StateDir: o.stateDir, AuditFile: o.auditFile, ConfigDir: o.configDir, PolicyFile: o.policyFile, LogFile: logFile, AnchorFile: anchorFile(o.managedConfig)},
		Prover:  newProver(c.pres, o),
		TempDir: tempDir,
		Audit:   func(event string) error { return appendAudit(o.auditFile, event) },
	}
	// Without a usable taint store the dashboard still runs: it cannot show or release taint, and says so.
	if ts, err := taint.Open(o.stateDir); err == nil {
		deps.Taint = ts
	}
	if cf := os.Getenv("ZASLON_CONFIG"); cf != "" {
		deps.Paths.ConfigFile = cf
	}
	deps.Grants = grantsDeps(o, deps.Paths)
	b := uiapp.New(c.app, deps)
	b.Refresh(ctx)
	return b, func() { _ = lg.Close(); _ = idx.Close() }, nil
}

func tempDir(pattern string) (string, func(), error) {
	d, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", nil, fmt.Errorf("temporary directory: %w", err)
	}
	return d, func() { _ = os.RemoveAll(d) }, nil
}

// appendAudit records a change that the guard commands do not record.
func appendAudit(path, event string) error {
	l, err := audit.Open(path)
	if err != nil {
		return fmt.Errorf("audit log: %w", err)
	}
	if err := l.Append(audit.Entry{Version: 1, Event: event, Tool: "ui", ConfirmedBy: "ui"}); err != nil {
		return fmt.Errorf("audit entry: %w", err)
	}
	return nil
}

// newProver reads the configuration of the guard, the managed file included,
// each time it is asked for a proof.
func newProver(base presence.Config, o options) prover {
	return prover{
		base: base,
		resolve: func() (config.Resolved, error) {
			path := os.Getenv("ZASLON_CONFIG")
			if path == "" {
				path = filepath.Join(o.configDir, "config.yml")
			}
			res, err := config.Resolve(config.Sources{FS: osfs.FS{}, Path: path, ManagedPath: o.managedConfig, Getenv: os.Getenv})
			if err != nil {
				return res, fmt.Errorf("configuration: %w", err)
			}
			return res, nil
		},
		chain: presenceChain,
		grace: func(cfg presence.Config) presence.Grace {
			return presence.Grace{FS: osfs.FS{}, Path: filepath.Join(o.configDir, cfg.Grace.File), Mode: 0o600, Cfg: cfg.Grace, Now: time.Now}
		},
	}
}

// anchorFile is the anchor store next to the managed config file, where an
// administrator or a root job writes anchors. Empty without a managed file.
func anchorFile(managedConfig string) string {
	if managedConfig == "" {
		return ""
	}
	cfg, err := anchor.DefaultConfig()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(managedConfig), cfg.Files.Anchors)
}
