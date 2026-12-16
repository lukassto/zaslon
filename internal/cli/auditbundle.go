package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/audit/anchor"
	"github.com/lukassto/zaslon/internal/audit/bundle"
	"github.com/lukassto/zaslon/internal/audit/view"
	"github.com/lukassto/zaslon/internal/version"
)

// bundleFileMode is the mode of a bundle file. It holds entries of the audit
// log, which is private too.
const bundleFileMode fs.FileMode = 0o600

// stdoutName as --out writes the bundle to standard output.
const stdoutName = "-"

// exportBundle handles `audit export --out`: it walks the chain once, collects
// the selected entries and the commitments up to the covering anchor, and
// writes the bundle. A log that does not verify, or that disagrees with its
// anchor, yields no bundle at all.
func (c auditCmd) exportBundle(file, out, anchorsArg string, f view.Filter) int {
	cfg, err := bundle.DefaultConfig()
	if err != nil {
		return c.fail(err)
	}
	path, code := c.logPath(file)
	if code != ExitOK {
		return code
	}
	anchors, code := c.exportAnchors(anchorsArg)
	if code != ExitOK {
		return code
	}
	layout := timeLayout()
	b := bundle.NewBuilder(cfg, anchors, func(e audit.Entry) bool { return f.Match(e, layout) })
	rep, err := audit.Scan(path, b.Visit)
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return ExitFail
	}
	if err != nil {
		return c.fail(err)
	}
	if !rep.OK {
		c.printf(c.Err, "cli.audit.export_broken", "line", itoa(rep.BadLine))
		return ExitFail
	}
	doc, err := b.Finish(bundle.Meta{Now: c.Now(), TimeLayout: layout, ZaslonVersion: version.Version, Filter: filterMeta(f, layout)})
	if err != nil {
		return c.exportError(err)
	}
	raw, err := bundle.Encode(doc)
	if err != nil {
		return c.fail(err)
	}
	if code := c.writeBundle(out, raw); code != ExitOK {
		return code
	}
	m := doc.Manifest
	c.printf(c.Err, "cli.audit.export_done", "path", out, "entries", itoa(m.Entries), "omitted", itoa(m.Omitted), "first", itoa(m.FirstIndex), "last", itoa(m.LastIndex))
	return ExitOK
}

// logPath resolves the log to read.
func (c auditCmd) logPath(file string) (string, int) {
	if file != "" {
		return file, ExitOK
	}
	res, err := c.resolve(nil)
	if err != nil {
		return "", c.fail(err)
	}
	path, err := c.auditPath(res.Config)
	if err != nil {
		return "", c.fail(err)
	}
	return path, ExitOK
}

// exportAnchors loads the anchors the export may use: the file --anchors names,
// or the one in the managed directory.
func (c auditCmd) exportAnchors(arg string) ([]anchor.Anchor, int) {
	path := arg
	if path == "" {
		if c.Platform.ManagedConfig == "" {
			c.printf(c.Err, "cli.audit.export_no_store")
			return nil, ExitFail
		}
		path = filepath.Join(filepath.Dir(c.Platform.ManagedConfig), c.anchorConfig().Files.Anchors)
	}
	all, err := (anchor.FileStore{FS: c.FS, Path: path}).Load()
	if err != nil {
		return nil, c.fail(err)
	}
	if len(all) == 0 {
		c.printf(c.Err, "cli.audit.export_no_anchor", "path", path)
		return nil, ExitFail
	}
	return all, ExitOK
}

// exportError words a refusal of the builder.
func (c auditCmd) exportError(err error) int {
	keys := map[error]string{
		bundle.ErrNoEntries: "cli.audit.export_none",
		bundle.ErrNoAnchor:  "cli.audit.export_uncovered",
		bundle.ErrMismatch:  "cli.audit.export_mismatch",
		bundle.ErrTooLarge:  "cli.audit.export_too_large",
	}
	for sentinel, key := range keys {
		if errors.Is(err, sentinel) {
			c.printf(c.Err, key)
			return ExitFail
		}
	}
	return c.fail(err)
}

// writeBundle writes the file, and never over an existing one: a bundle is
// something to hand on, and silently replacing one is how the wrong file gets sent.
func (c auditCmd) writeBundle(out string, raw []byte) int {
	if out == stdoutName {
		if _, err := c.Out.Write(raw); err != nil {
			return c.fail(err)
		}
		return ExitOK
	}
	if _, err := c.FS.ReadFile(out); err == nil {
		c.printf(c.Err, "cli.audit.export_exists", "path", out)
		return ExitFail
	}
	if err := c.FS.WriteFile(out, raw, bundleFileMode); err != nil {
		return c.fail(err)
	}
	return ExitOK
}

// filterMeta describes the filter for the manifest. Times are written as
// instants, because "7d" says nothing a week later.
func filterMeta(f view.Filter, layout string) map[string]string {
	m := map[string]string{}
	for k, v := range map[string]string{"rule": f.Rule, "verdict": f.Verdict, "tool": f.Tool, "session": f.Session} {
		if v != "" {
			m[k] = v
		}
	}
	if f.Monitored {
		m["monitored"] = "true"
	}
	if !f.Since.IsZero() {
		m["since"] = f.Since.UTC().Format(layout)
	}
	if !f.Until.IsZero() {
		m["until"] = f.Until.UTC().Format(layout)
	}
	return m
}

// verifyExportArgs handles `audit verify-export`.
func (c auditCmd) verifyExportArgs(args []string) int {
	fl := c.newFlags("audit verify-export")
	pubkey := fl.String("pubkey", "", "")
	if done, code := c.parse(fl, args, "cli.usage.audit"); done {
		return code
	}
	if fl.NArg() != 1 {
		return c.usageError("cli.usage.audit", "")
	}
	return c.verifyExport(fl.Arg(0), *pubkey)
}

func (c auditCmd) verifyExport(path, pubkeyFile string) int {
	cfg, err := bundle.DefaultConfig()
	if err != nil {
		return c.fail(err)
	}
	raw, err := c.readBundle(path)
	if errors.Is(err, fs.ErrNotExist) {
		c.printf(c.Err, "cli.audit.missing", "path", path)
		return ExitFail
	}
	if err != nil {
		return c.fail(err)
	}
	// Only a key named on the command line pins. The default places hold the
	// key of this machine, and a bundle from someone else is signed by theirs.
	pub := ""
	if pubkeyFile != "" {
		if pub, err = c.pinnedPub(pubkeyFile); err != nil {
			c.printf(c.Err, "cli.audit.anchor_key_unreadable", "error", err.Error())
			return ExitFail
		}
	}
	res := bundle.Verify(cfg, raw, pub)
	c.printf(c.Out, "cli.audit.bundle_file", "path", path)
	for _, p := range res.Problems {
		c.printf(c.Out, "cli.audit.bundle_problem."+p.Code, "index", itoa(p.Index))
	}
	if !res.OK() {
		c.printf(c.Out, "cli.audit.status_broken")
		return ExitFail
	}
	c.reportBundle(res.Info, pub != "")
	return ExitOK
}

// readBundle reads the file, or standard input for "-". The size limit of the
// format is checked by Verify, after the read.
func (c auditCmd) readBundle(path string) ([]byte, error) {
	if path == stdoutName {
		raw, err := io.ReadAll(c.In)
		if err != nil {
			return nil, fmt.Errorf("read standard input: %w", err)
		}
		return raw, nil
	}
	return c.FS.ReadFile(path)
}

// reportBundle prints what a verified bundle proves, in stable lines.
func (c auditCmd) reportBundle(i bundle.Info, pinned bool) {
	c.printf(c.Out, "cli.audit.bundle_entries", "shown", itoa(i.Entries), "omitted", itoa(i.Omitted))
	c.printf(c.Out, "cli.audit.bundle_positions", "first", itoa(i.FirstIndex), "last", itoa(i.LastIndex))
	c.printf(c.Out, "cli.audit.bundle_times", "first", i.FirstTime, "last", i.LastTime)
	if !i.StartsChain {
		c.printf(c.Out, "cli.audit.bundle_partial")
	}
	c.printf(c.Out, "cli.audit.bundle_anchor", "count", strconv.Itoa(i.AnchorCount), "time", i.AnchorTime)
	c.printf(c.Out, "cli.audit.bundle_trust_"+string(i.Trust), "key", i.Pub)
	if !pinned && i.Trust == bundle.TrustNamed {
		c.printf(c.Err, "cli.audit.bundle_unpinned")
	}
	c.printf(c.Out, "cli.audit.bundle_head", "hash", i.Head)
	c.printf(c.Out, "cli.audit.status_ok")
	c.printf(c.Err, "cli.audit.bundle_limits")
}
