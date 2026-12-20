package update

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// GitHub reads releases from the GitHub REST API and downloads assets. It is
// the only place that knows the API's shape.
type GitHub struct {
	cfg Config
	f   *fetcher
}

// NewGitHub builds the source. env is the injected environment lookup (for the
// optional token), currentVersion only goes into the User-Agent.
func NewGitHub(cfg Config, h HTTPClient, env func(string) string, currentVersion string) (*GitHub, error) {
	f, err := newFetcher(cfg, h, env, currentVersion)
	if err != nil {
		return nil, err
	}
	return &GitHub{cfg: cfg, f: f}, nil
}

type apiRelease struct {
	TagName    string     `json:"tag_name"`
	Body       string     `json:"body"`
	HTMLURL    string     `json:"html_url"`
	Published  string     `json:"published_at"`
	Draft      bool       `json:"draft"`
	Prerelease bool       `json:"prerelease"`
	Assets     []apiAsset `json:"assets"`
}

type apiAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Latest returns the latest published, non-prerelease release.
func (g *GitHub) Latest(ctx context.Context) (Release, error) {
	return g.fetch(ctx, g.cfg.LatestPath, "")
}

// ByVersion returns the release of exactly that version. The API answer must
// carry the tag that was asked for.
func (g *GitHub) ByVersion(ctx context.Context, v Version) (Release, error) {
	rel, err := g.fetch(ctx, g.cfg.TagPath, g.cfg.Assets.TagPrefix+v.String())
	if err != nil {
		return Release{}, err
	}
	if rel.Version.Compare(v) != 0 {
		return Release{}, newErr(ErrBadRelease, "error.bad_release", "detail", "tag differs from the request")
	}
	return rel, nil
}

// Download implements Downloader.
func (g *GitHub) Download(ctx context.Context, rawURL string, w io.Writer, limit int64) error {
	return g.f.get(ctx, rawURL, "application/octet-stream", w, limit, g.cfg.Timeouts.Download)
}

func (g *GitHub) fetch(ctx context.Context, path, tag string) (Release, error) {
	p := expand(path, map[string]string{"repository": g.cfg.Repository, "tag": tag})
	var buf bytes.Buffer
	err := g.f.get(ctx, g.cfg.APIBaseURL+p, g.cfg.Accept, &buf, g.cfg.Limits.APIBytes, g.cfg.Timeouts.Request)
	if err != nil {
		return Release{}, err
	}
	return g.decode(buf.Bytes())
}

func (g *GitHub) decode(data []byte) (Release, error) {
	var ar apiRelease
	if err := json.Unmarshal(data, &ar); err != nil {
		return Release{}, newErr(ErrBadRelease, "error.bad_release", "detail", "not valid JSON")
	}
	v, err := ParseVersion(ar.TagName)
	if err != nil {
		return Release{}, newErr(ErrBadRelease, "error.bad_release", "detail", fmt.Sprintf("tag %q is not a version", ar.TagName))
	}
	if ar.Draft {
		return Release{}, newErr(ErrBadRelease, "error.bad_release", "detail", "release is a draft")
	}
	rel := Release{
		Tag: ar.TagName, Version: v, PageURL: ar.HTMLURL, Prerelease: ar.Prerelease,
		Notes: cleanNotes(ar.Body, g.cfg.Limits.NotesBytes),
	}
	// A missing or odd date is left out, the release is still valid.
	if t, err := time.Parse(time.RFC3339, ar.Published); err == nil {
		rel.Published = t
	}
	for _, a := range ar.Assets {
		rel.Assets = append(rel.Assets, Asset(a))
	}
	return rel, nil
}
