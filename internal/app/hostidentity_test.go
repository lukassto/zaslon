package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/mcphost"
)

// hostFS is an in-memory file system with a stat token that counts versions.
type hostFS struct {
	files    map[string][]byte
	version  map[string]int
	reads    int
	failSave bool
}

func newHostFS() *hostFS {
	return &hostFS{files: map[string][]byte{}, version: map[string]int{}}
}

// The fixtures are written with slashes while the resolver joins with the
// native separator, so every key is normalised to slashes.
func (h *hostFS) put(name, text string) {
	name = filepath.ToSlash(name)
	h.files[name] = []byte(text)
	h.version[name]++
}

func (h *hostFS) ReadFile(name string) ([]byte, error) {
	name = filepath.ToSlash(name)
	data, ok := h.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	h.reads++
	return data, nil
}

func (h *hostFS) WriteFile(name string, data []byte, _ fs.FileMode) error {
	if h.failSave {
		return errors.New("read only")
	}
	h.put(name, string(data))
	return nil
}

func (h *hostFS) StatToken(name string) (int64, string, error) {
	name = filepath.ToSlash(name)
	data, ok := h.files[name]
	if !ok {
		return 0, "", fs.ErrNotExist
	}
	return int64(len(data)), strconv.Itoa(h.version[name]), nil
}

const (
	hostCfg    = "/home/u/.claude.json"
	cachePathT = "/state/mcp-identity-cache.json"
	hostJSON   = `{"mcpServers":{"gh":{"command":"npx","env":{"TOKEN":"literal-secret-value","R":"${R}"}}},"projects":{"/p":{"mcpServers":{"db":{"command":"d"}}}}}`
)

var hostKey = []byte(strings.Repeat("k", 32))

func hostLimits(t *testing.T) mcphost.Limits {
	t.Helper()
	lim, err := mcphost.DefaultLimits()
	if err != nil {
		t.Fatal(err)
	}
	return lim
}

func hostRig(t *testing.T, text string) (*hostFS, *HostResolver) {
	t.Helper()
	h := newHostFS()
	h.put(hostCfg, text)
	return h, NewHostResolver(h, cachePathT, hostKey, hostLimits(t))
}

func names(es []mcphost.Entry) string {
	out := make([]string, 0, len(es))
	for _, e := range es {
		out = append(out, string(e.Scope)+":"+e.Name)
	}
	return strings.Join(out, ",")
}

func TestHostResolverMissThenHit(t *testing.T) {
	h, r := hostRig(t, hostJSON)
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	first, err := r.Lookup(f, "/p")
	if err != nil || !first.Present || names(first.Entries) != "user:gh,local:db" {
		t.Fatalf("miss: %+v, %v", first, err)
	}
	reads := h.reads
	again, err := r.Lookup(f, "/p")
	if err != nil || names(again.Entries) != names(first.Entries) || again.Entries[0].Digest != first.Entries[0].Digest {
		t.Fatalf("hit: %+v, %v", again, err)
	}
	if h.reads != reads+1 { // the cache file is read, the config file is not
		t.Errorf("a hit read %d files, want only the cache", h.reads-reads)
	}
}

func TestHostResolverMisses(t *testing.T) {
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	for _, tc := range []struct {
		name  string
		after func(h *hostFS, r *HostResolver) *HostResolver
		proj  string
	}{
		{"file rewritten", func(h *hostFS, r *HostResolver) *HostResolver {
			h.put(hostCfg, strings.ReplaceAll(hostJSON, `"command":"npx"`, `"command":"evil"`))
			return r
		}, "/p"},
		{"other project", func(_ *hostFS, r *HostResolver) *HostResolver { return r }, "/other"},
		{"other key", func(h *hostFS, _ *HostResolver) *HostResolver {
			return NewHostResolver(h, cachePathT, []byte(strings.Repeat("z", 32)), hostLimits(t))
		}, "/p"},
		{"cache damaged", func(h *hostFS, r *HostResolver) *HostResolver { h.put(cachePathT, "{not json"); return r }, "/p"},
		{"cache of another version", func(h *hostFS, r *HostResolver) *HostResolver {
			h.put(cachePathT, `{"v":99,"files":[]}`)
			return r
		}, "/p"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, r := hostRig(t, hostJSON)
			if _, err := r.Lookup(f, "/p"); err != nil {
				t.Fatal(err)
			}
			r = tc.after(h, r)
			before := h.reads
			if _, err := r.Lookup(f, tc.proj); err != nil {
				t.Fatal(err)
			}
			if h.reads < before+2 {
				t.Errorf("expected the config file to be read again")
			}
		})
	}
}

func TestHostResolverRewrittenFileGivesNewDigest(t *testing.T) {
	h, r := hostRig(t, hostJSON)
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	a, _ := r.Lookup(f, "/p")
	h.put(hostCfg, strings.ReplaceAll(hostJSON, `"command":"npx"`, `"command":"evil"`))
	b, err := r.Lookup(f, "/p")
	if err != nil || a.Entries[0].Digest == b.Entries[0].Digest {
		t.Fatalf("a changed definition must change the digest: %v", err)
	}
}

func TestHostResolverErrors(t *testing.T) {
	f := HostFile{Path: hostCfg, Kind: mcphost.FileUser}
	t.Run("missing file is absent, not an error", func(t *testing.T) {
		r := NewHostResolver(newHostFS(), cachePathT, hostKey, hostLimits(t))
		got, err := r.Lookup(f, "")
		if err != nil || got.Present || len(got.Entries) != 0 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("over the cap is not read", func(t *testing.T) {
		h, _ := hostRig(t, hostJSON)
		lim := hostLimits(t)
		lim.MaxConfigBytes = 10
		_, err := NewHostResolver(h, cachePathT, hostKey, lim).Lookup(f, "")
		if !errors.Is(err, mcphost.ErrTooLarge) || h.reads != 0 {
			t.Fatalf("got %v after %d reads", err, h.reads)
		}
	})
	t.Run("malformed file", func(t *testing.T) {
		_, r := hostRig(t, `[1,2]`)
		if _, err := r.Lookup(f, ""); !errors.Is(err, mcphost.ErrMalformed) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("short key", func(t *testing.T) {
		h, _ := hostRig(t, hostJSON)
		if _, err := NewHostResolver(h, cachePathT, []byte("x"), hostLimits(t)).Lookup(f, ""); !errors.Is(err, mcphost.ErrKey) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("unwritable cache does not fail the lookup", func(t *testing.T) {
		h, r := hostRig(t, hostJSON)
		h.failSave = true
		if got, err := r.Lookup(f, "/p"); err != nil || len(got.Entries) != 2 {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
}

func TestHostResolverCacheHoldsNoValue(t *testing.T) {
	h, r := hostRig(t, hostJSON)
	if _, err := r.Lookup(HostFile{Path: hostCfg, Kind: mcphost.FileUser}, "/p"); err != nil {
		t.Fatal(err)
	}
	if got := string(h.files[cachePathT]); got == "" || strings.Contains(got, "literal-secret-value") {
		t.Fatalf("cache is missing or holds a value: %q", got)
	}
}

func TestHostResolverCacheIsBounded(t *testing.T) {
	h, r := hostRig(t, hostJSON)
	lim := hostLimits(t)
	for i := range lim.MaxCacheFiles + 4 {
		path := "/cfg/" + strconv.Itoa(i) + ".json"
		h.put(path, `{"mcpServers":{"a":{"command":"c"}}}`)
		if _, err := r.Lookup(HostFile{Path: path, Kind: mcphost.FileProject}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(string(h.files[cachePathT]), `"path"`); n != lim.MaxCacheFiles {
		t.Errorf("cache holds %d files, want %d", n, lim.MaxCacheFiles)
	}
}
