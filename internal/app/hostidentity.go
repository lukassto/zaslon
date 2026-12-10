package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/lukassto/zaslon/internal/mcphost"
)

// hostCacheVersion is the format of mcp-identity-cache.json.
const hostCacheVersion = 1

const hostCacheMode = 0o600

// hostCacheTag is mixed into the key tag, so the tag is not an HMAC of
// anything else that is keyed with the same key.
const hostCacheTag = "zaslon mcp identity cache v1"

// HostFiles is the part of the file system the identity lookup needs.
// StatToken returns the size of a file and a token that changes whenever the
// file is rewritten. [osfs.FS] satisfies it.
type HostFiles interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
	StatToken(name string) (size int64, token string, err error)
}

// HostFile names one host config file to read.
type HostFile struct {
	Path string
	Kind mcphost.FileKind
}

// HostIdentities is the identities found in one host config file. Present is
// false when the file does not exist, which is not an error: a managed file
// that is absent means no managed servers.
type HostIdentities struct {
	Present bool
	Entries []mcphost.Entry
}

// HostResolver reads the launch identities of the servers in host config
// files. It keeps the result per file in a cache in the state directory, keyed
// by the stat token of the file, because every hook call is its own process
// and the per-user file of the host is large and rewritten often. The cache is
// only a speed-up: a missing, damaged or foreign one is a miss, and a file that
// cannot be read or is over the size cap has no identity at all.
type HostResolver struct {
	files     HostFiles
	cachePath string
	key       []byte
	lim       mcphost.Limits
}

// NewHostResolver returns a resolver. key is the local identity key and cachePath
// the cache file in the state directory.
func NewHostResolver(files HostFiles, cachePath string, key []byte, lim mcphost.Limits) *HostResolver {
	return &HostResolver{files: files, cachePath: cachePath, key: key, lim: lim}
}

// hostCache is the content of the cache file. It holds digests, summaries and
// names, never an environment value.
type hostCache struct {
	Version int             `json:"v"`
	KeyTag  string          `json:"key_tag"`
	Files   []hostCacheFile `json:"files"`
}

type hostCacheFile struct {
	Path    string           `json:"path"`
	Kind    mcphost.FileKind `json:"kind"`
	Project string           `json:"project"`
	Token   string           `json:"token"`
	Entries []mcphost.Entry  `json:"entries"`
}

func (c hostCacheFile) is(f HostFile, project string) bool {
	return c.Path == f.Path && c.Kind == f.Kind && c.Project == project
}

// Lookup returns the identities of a file. project selects the local
// definitions of a per-user file. Errors are those of [mcphost.Parse] and
// [mcphost.ErrKey], plus the read error of a file that exists but cannot be
// read. The caller treats every error as "identity unavailable".
func (r *HostResolver) Lookup(f HostFile, project string) (HostIdentities, error) {
	size, token, err := r.files.StatToken(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return HostIdentities{}, nil
	}
	if err != nil {
		return HostIdentities{}, err //nolint:wrapcheck // the file system error says it all
	}
	if size > int64(r.lim.MaxConfigBytes) {
		return HostIdentities{}, mcphost.ErrTooLarge
	}
	cache := r.loadCache()
	for _, c := range cache.Files {
		if c.is(f, project) && c.Token == token {
			return HostIdentities{Present: true, Entries: c.Entries}, nil
		}
	}
	entries, err := r.extract(f, project)
	if err != nil {
		return HostIdentities{}, err
	}
	r.storeCache(cache, hostCacheFile{Path: f.Path, Kind: f.Kind, Project: project, Token: token, Entries: entries})
	return HostIdentities{Present: true, Entries: entries}, nil
}

func (r *HostResolver) extract(f HostFile, project string) ([]mcphost.Entry, error) {
	data, err := r.files.ReadFile(f.Path)
	if err != nil {
		return nil, err //nolint:wrapcheck // the file system error says it all
	}
	defs, err := mcphost.Parse(f.Kind, data, project, r.lim)
	if err != nil {
		return nil, err //nolint:wrapcheck // sentinel errors of the package are the contract
	}
	entries := make([]mcphost.Entry, 0, len(defs))
	for _, d := range defs {
		e, err := mcphost.Identify(d, r.key, r.lim)
		if err != nil {
			return nil, err //nolint:wrapcheck // ErrKey
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func (r *HostResolver) keyTag() string {
	mac := hmac.New(sha256.New, r.key)
	mac.Write([]byte(hostCacheTag))
	return hex.EncodeToString(mac.Sum(nil)[:8])
}

// loadCache returns the cache, or an empty one when the file is missing, too
// large, damaged, of another version or made under another key.
func (r *HostResolver) loadCache() hostCache {
	empty := hostCache{Version: hostCacheVersion, KeyTag: r.keyTag()}
	data, err := r.files.ReadFile(r.cachePath)
	if err != nil || len(data) > r.lim.MaxCacheBytes {
		return empty
	}
	var c hostCache
	if json.Unmarshal(data, &c) != nil || c.Version != hostCacheVersion || c.KeyTag != empty.KeyTag {
		return empty
	}
	return c
}

// storeCache puts the new entry first and drops the oldest beyond the limit.
// A failed write is ignored: the next call is a miss and nothing else.
func (r *HostResolver) storeCache(c hostCache, e hostCacheFile) {
	kept := []hostCacheFile{e}
	for _, old := range c.Files {
		if len(kept) >= r.lim.MaxCacheFiles {
			break
		}
		if !old.is(HostFile{Path: e.Path, Kind: e.Kind}, e.Project) {
			kept = append(kept, old)
		}
	}
	c.Files = kept
	out, err := json.Marshal(c)
	if err != nil || len(out) > r.lim.MaxCacheBytes {
		return
	}
	_ = r.files.WriteFile(r.cachePath, append(out, '\n'), hostCacheMode)
}
