package update

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// Platform is the operating system and architecture to install for.
type Platform struct {
	GOOS   string
	GOARCH string
}

// Plan names exactly what an update downloads.
type Plan struct {
	Release    Release
	Platform   Platform
	Format     string
	Archive    Asset
	Checksums  Asset
	Bundle     Asset
	BinaryName string
}

// NewPlan picks the archive for the platform and the checksums file. It
// refuses platforms the release is not built for and URLs that leave the
// allowed hosts, so Apply only ever sees vetted downloads.
func NewPlan(cfg Config, rel Release, p Platform) (Plan, error) {
	if !slices.Contains(cfg.Platforms, p.GOOS+"/"+p.GOARCH) {
		return Plan{}, newErr(ErrUnsupportedPlatform, "error.unsupported_platform", "platform", p.GOOS+"/"+p.GOARCH)
	}
	a := cfg.Assets
	format := a.ArchiveFormats[defaultKey]
	if f, ok := a.ArchiveFormats[p.GOOS]; ok {
		format = f
	}
	archiveName := expand(a.ArchiveName, map[string]string{
		"project": a.Project, "version": rel.Version.String(), "os": p.GOOS, "arch": p.GOARCH,
	}) + "." + format
	plan := Plan{Release: rel, Platform: p, Format: format, BinaryName: a.BinaryName + a.BinarySuffix[p.GOOS]}
	var err error
	if plan.Archive, err = pick(cfg, rel, archiveName); err != nil {
		return Plan{}, err
	}
	if plan.Checksums, err = pick(cfg, rel, a.ChecksumsName); err != nil {
		return Plan{}, err
	}
	bundle := a.ChecksumsName + cfg.Signature.BundleSuffix
	if plan.Bundle, err = pick(cfg, rel, bundle); err != nil {
		if errors.Is(err, ErrNoAsset) {
			return Plan{}, newErr(ErrSignatureMissing, "error.signature_missing", "name", bundle)
		}
		return Plan{}, err
	}
	return plan, nil
}

func pick(cfg Config, rel Release, name string) (Asset, error) {
	asset, ok := rel.Find(name)
	if !ok {
		return Asset{}, newErr(ErrNoAsset, "error.no_asset", "name", name)
	}
	u, err := url.Parse(asset.URL)
	if err != nil || strings.TrimSpace(asset.URL) == "" {
		return Asset{}, newErr(ErrInsecureURL, "error.insecure_url", "url", "unparsable")
	}
	if err := checkURL(u, cfg.AllowedHosts); err != nil {
		return Asset{}, err
	}
	return asset, nil
}
