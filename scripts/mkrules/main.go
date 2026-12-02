// Command mkrules builds the rules bundle of a release:
//
//	go run ./scripts/mkrules -version 1.2.0 -mtime 1764000000 -out build
//
// It writes build/zaslon-rules_1.2.0.tar.gz with the built-in pack YAMLs, the
// shared lists, the access data and a manifest with the bundle version, the
// schema, the compatible binary range and the SHA-256 of every file. The
// release workflow signs the archive with cosign and GoReleaser lists it in
// checksums.txt, so the same signature and attestation that cover the binaries
// cover the rules. The archive is reproducible: the same sources and mtime give
// the same bytes.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/lukassto/zaslon/internal/policy"
)

const (
	outPerm = 0o644
	dirPerm = 0o755
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) //nolint:forbidigo // composition root.
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mkrules", flag.ContinueOnError)
	fs.SetOutput(stderr)
	version := fs.String("version", "", "bundle version without a tag prefix, for example 1.2.0")
	out := fs.String("out", "build", "directory for the archive")
	minBin := fs.String("min-binary", "", "lowest compatible binary version (default: bundle/settings.yml)")
	maxBin := fs.String("max-binary", "", "highest compatible binary version (default: none)")
	mtime := fs.Int64("mtime", 0, "modification time of the archive entries, unix seconds")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	name, err := write(*version, *out, *minBin, *maxBin, *mtime)
	if err != nil {
		fmt.Fprintln(stderr, "mkrules:", err)
		return 1
	}
	fmt.Fprintln(stdout, name)
	return 0
}

// write builds the archive and returns its path.
func write(version, dir, minBinary, maxBinary string, mtime int64) (string, error) {
	files, err := policy.BundleFiles(version, minBinary, maxBinary)
	if err != nil {
		return "", fmt.Errorf("build bundle: %w", err)
	}
	raw, err := policy.BundleArchive(files, time.Unix(mtime, 0).UTC())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, dirPerm); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	path := filepath.Join(dir, "zaslon-rules_"+version+".tar.gz")
	if err := os.WriteFile(path, raw, outPerm); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return path, nil
}
