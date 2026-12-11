package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sort"
)

// pinFormat is the version of the pin file.
const pinFormat = 1

const pinFileMode = 0o600

// Files is the part of the file system the pin store needs.
type Files interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// ToolPin is what the hook has seen of one tool: the top level fields of its
// input. The host does not hand the schema of a tool to a hook, so the set of
// input fields is the closest the hook gets to "the shape of the tool".
type ToolPin struct {
	Keys []string `json:"keys"`
	Hash string   `json:"hash"`
}

// ServerPins are the tools of one server that a person or a first use pinned,
// and the ones that asked and wait for a decision.
type ServerPins struct {
	Tools   map[string]ToolPin `json:"tools"`
	Pending map[string]ToolPin `json:"pending,omitempty"`
}

// PinFile is the content of the pin store.
type PinFile struct {
	Version int                    `json:"version"`
	Servers map[string]*ServerPins `json:"servers"`
}

// PinState is how a call compares to the pins of its server.
type PinState int

// Pin states.
const (
	// PinNone: the server has no pins yet.
	PinNone PinState = iota
	// PinMatch: the tool is pinned and the input shows no new field.
	PinMatch
	// PinNew: the server has pins and the tool is not among them.
	PinNew
	// PinChanged: the tool is pinned and the input has a field that is not.
	PinChanged
)

// Locker takes an exclusive lock on a file and returns the release function.
// The composition root passes the same lock the taint store uses.
type Locker interface {
	Lock(path string) (func(), error)
}

// lockSuffix is appended to the pin file name to get the lock file.
const lockSuffix = ".lock"

// PinStore reads and writes the pin file.
type PinStore struct {
	fs     Files
	path   string
	lim    Limits
	locker Locker
}

// WithLocker makes every change of the store hold a lock for its whole read,
// modify and write, so two hooks that run at once do not lose a record. A
// store without a locker is for tests and for read-only use.
func (s *PinStore) WithLocker(l Locker) *PinStore {
	s.locker = l
	return s
}

// update runs one read-modify-write under the lock. fn returns whether it
// changed the file and how many items it changed.
func (s *PinStore) update(fn func(f *PinFile) (n int, changed bool)) (int, error) {
	if s.locker != nil {
		unlock, err := s.locker.Lock(s.path + lockSuffix)
		if err != nil {
			return 0, fmt.Errorf("mcp pins: lock: %w", err)
		}
		defer unlock()
	}
	f, err := s.Load()
	if err != nil {
		return 0, err
	}
	n, changed := fn(&f)
	if !changed {
		return n, nil
	}
	return n, s.save(f)
}

// OpenPins returns the store at path. Nothing is read until it is used.
func OpenPins(files Files, path string, lim Limits) *PinStore {
	return &PinStore{fs: files, path: path, lim: lim}
}

// Path is the pin file.
func (s *PinStore) Path() string { return s.path }

// Load reads the pin file. A missing file is an empty store. A file that is
// too large, damaged or of another version is an error: the caller asks.
func (s *PinStore) Load() (PinFile, error) {
	data, err := s.fs.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return PinFile{Version: pinFormat, Servers: map[string]*ServerPins{}}, nil
	}
	if err != nil {
		return PinFile{}, fmt.Errorf("mcp pins: %w", err)
	}
	if len(data) > s.lim.MaxPinFileBytes {
		return PinFile{}, errors.New("mcp pins: file too large")
	}
	var f PinFile
	if err := json.Unmarshal(data, &f); err != nil || f.Version != pinFormat || f.Servers == nil {
		return PinFile{}, errors.New("mcp pins: file is damaged")
	}
	return f, nil
}

func (s *PinStore) save(f PinFile) error {
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("mcp pins: %w", err)
	}
	if err := s.fs.WriteFile(s.path, append(out, '\n'), pinFileMode); err != nil {
		return fmt.Errorf("mcp pins: %w", err)
	}
	return nil
}

// Shape builds the pin of a tool from the fields of one call.
func Shape(keys []string, limit int) ToolPin {
	ks := slices.Clone(keys)
	sort.Strings(ks)
	ks = slices.Compact(ks)
	if len(ks) > limit {
		ks = ks[:limit]
	}
	sum := sha256.Sum256([]byte(fmt.Sprint(ks)))
	return ToolPin{Keys: ks, Hash: hex.EncodeToString(sum[:8])}
}

// Check compares one call to the pins. A call whose input has fewer fields
// than the pin matches: optional fields come and go.
func (f PinFile) Check(server, tool string, keys []string) PinState {
	sp := f.Servers[server]
	if sp == nil || len(sp.Tools) == 0 {
		return PinNone
	}
	pin, ok := sp.Tools[tool]
	if !ok {
		return PinNew
	}
	for _, k := range keys {
		if !slices.Contains(pin.Keys, k) {
			return PinChanged
		}
	}
	return PinMatch
}

// Learn records the first use of a server: the tool and its fields become
// pinned. It does nothing for a server that has pins, which changes only by
// [PinStore.Accept]. A server that already has pins is answered from an
// unlocked read, so the common call takes no lock.
func (s *PinStore) Learn(server, tool string, keys []string) error {
	if f, err := s.Load(); err == nil {
		if sp := f.Servers[server]; sp != nil && len(sp.Tools) > 0 {
			return nil
		}
	}
	_, err := s.update(func(f *PinFile) (int, bool) {
		if sp := f.Servers[server]; sp != nil && len(sp.Tools) > 0 {
			return 0, false
		}
		if len(f.Servers) >= s.lim.MaxPinServers {
			return 0, false
		}
		f.Servers[server] = &ServerPins{Tools: map[string]ToolPin{tool: Shape(keys, s.lim.MaxKeys)}}
		return 1, true
	})
	return err
}

// Adopt pins a tool of a server that has pins, or the new fields of a pinned
// tool, without a person's `zaslon mcp pin`. The hook does this for a server
// that a person trusted and a tool class the trust grants. It reports whether
// the pin file changed.
func (s *PinStore) Adopt(server, tool string, keys []string) (bool, error) {
	changed := false
	_, err := s.update(func(f *PinFile) (int, bool) {
		sp := f.Servers[server]
		if sp == nil {
			return 0, false
		}
		if sp.Tools == nil {
			sp.Tools = map[string]ToolPin{}
		}
		prev, seen := sp.Tools[tool]
		if !seen && len(sp.Tools) >= s.lim.MaxPinTools {
			return 0, false
		}
		merged := Shape(append(slices.Clone(prev.Keys), keys...), s.lim.MaxKeys)
		if seen && merged.Hash == prev.Hash {
			return 0, false
		}
		sp.Tools[tool] = merged
		delete(sp.Pending, tool)
		changed = true
		return 1, true
	})
	return changed, err
}

// AddPending records a tool that asked because it is new or changed, so that
// `zaslon mcp pin` can accept it. The fields of a later call are merged in.
func (s *PinStore) AddPending(server, tool string, keys []string) error {
	_, err := s.update(func(f *PinFile) (int, bool) {
		sp := f.Servers[server]
		if sp == nil {
			return 0, false
		}
		if sp.Pending == nil {
			sp.Pending = map[string]ToolPin{}
		}
		prev, seen := sp.Pending[tool]
		if !seen && len(sp.Pending) >= s.lim.MaxPinTools {
			return 0, false
		}
		merged := Shape(append(slices.Clone(prev.Keys), keys...), s.lim.MaxKeys)
		if seen && merged.Hash == prev.Hash {
			return 0, false
		}
		sp.Pending[tool] = merged
		return 1, true
	})
	return err
}

// Accept moves pending tools of the server into its pins, all of them when no
// tool is named, and returns how many it moved. A pinned tool keeps the union
// of its fields.
func (s *PinStore) Accept(server string, tools ...string) (int, error) {
	return s.update(func(f *PinFile) (int, bool) {
		sp := f.Servers[server]
		if sp == nil {
			return 0, false
		}
		n := 0
		for name, p := range sp.Pending {
			if len(tools) > 0 && !slices.Contains(tools, name) {
				continue
			}
			if sp.Tools == nil {
				sp.Tools = map[string]ToolPin{}
			}
			cur := sp.Tools[name]
			sp.Tools[name] = Shape(append(slices.Clone(cur.Keys), p.Keys...), s.lim.MaxKeys)
			delete(sp.Pending, name)
			n++
		}
		return n, n > 0
	})
}

// Remove drops the pins of a server, or only of the named tools, and returns
// how many tools it dropped. A server with no pins left starts again with its
// next call, like a server never seen.
func (s *PinStore) Remove(server string, tools ...string) (int, error) {
	return s.update(func(f *PinFile) (int, bool) {
		sp := f.Servers[server]
		if sp == nil {
			return 0, false
		}
		n := 0
		if len(tools) == 0 {
			n = len(sp.Tools) + len(sp.Pending)
			delete(f.Servers, server)
		}
		for _, t := range tools {
			if _, ok := sp.Tools[t]; ok {
				delete(sp.Tools, t)
				n++
			}
			if _, ok := sp.Pending[t]; ok {
				delete(sp.Pending, t)
				n++
			}
		}
		if len(sp.Tools) == 0 && len(sp.Pending) == 0 {
			delete(f.Servers, server)
		}
		return n, n > 0
	})
}
