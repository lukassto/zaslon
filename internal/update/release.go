package update

import "time"

// Asset is one downloadable file of a release.
type Asset struct {
	Name string
	URL  string
	Size int64
}

// Release is what the API reports about one published release.
type Release struct {
	Tag     string
	Version Version
	Notes   string
	PageURL string
	// Published is when the release was published, the zero time when unknown.
	Published  time.Time
	Prerelease bool
	Assets     []Asset
}

// Find returns the asset with the exact name.
func (r Release) Find(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}
