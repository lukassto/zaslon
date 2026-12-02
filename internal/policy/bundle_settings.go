package policy

import (
	_ "embed" // the settings file is data, see bundle/settings.yml
	"errors"
	"fmt"
)

//go:embed bundle/settings.yml
var bundleSettingsYAML []byte

// BundleSettings is the data of bundle/settings.yml.
type BundleSettings struct {
	Schema     int          `yaml:"schema"`
	MinBinary  string       `yaml:"min_binary"`
	Manifest   string       `yaml:"manifest"`
	ListsFile  string       `yaml:"lists_file"`
	AccessFile string       `yaml:"access_file"`
	PackDir    string       `yaml:"pack_dir"`
	PackExt    string       `yaml:"pack_ext"`
	GuardPacks []string     `yaml:"guard_packs"`
	Limits     BundleLimits `yaml:"limits"`
}

// BundleLimits bound what a bundle may cost to read.
type BundleLimits struct {
	ArchiveBytes  int64 `yaml:"archive_bytes"`
	FileBytes     int64 `yaml:"file_bytes"`
	UnpackedBytes int64 `yaml:"unpacked_bytes"`
	Files         int   `yaml:"files"`
}

// LoadBundleSettings decodes the embedded settings.
func LoadBundleSettings() (BundleSettings, error) {
	var s BundleSettings
	if err := decodeStrict(bundleSettingsYAML, &s); err != nil {
		return s, fmt.Errorf("policy: bundle settings: %w", err)
	}
	if s.Schema <= 0 || s.Manifest == "" || s.PackDir == "" || s.Limits.Files <= 0 || s.Limits.ArchiveBytes <= 0 {
		return s, errors.New("policy: bundle settings are incomplete")
	}
	return s, nil
}

// PackPath is the archive path of a pack file.
func (s BundleSettings) PackPath(pack string) string { return s.PackDir + "/" + pack + s.PackExt }
