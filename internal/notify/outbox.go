package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Outbox is the directory of events that wait for a flush. The hook adds to it
// and a flush reads and removes from it.
type Outbox struct {
	FS   FS
	Dir  string
	Cfg  Config
	Now  func() time.Time
	Rand io.Reader
}

const fileExt = ".json"

// Add writes one event as its own file, atomically and with a private mode. At
// the limit the oldest files go first, so a runaway loop cannot fill the disk
// and a new event is never the one that is lost. It does nothing slow: one
// directory listing and one write.
func (o Outbox) Add(kind Kind, rule, project string) error {
	ev, err := NewEvent(o.Cfg, o.Rand, o.Now(), kind, rule, project)
	if err != nil {
		return err
	}
	return o.Put(Entry{Event: ev})
}

// Put writes an entry under its id, after making room.
func (o Outbox) Put(e Entry) error {
	if err := o.makeRoom(e.ID); err != nil {
		return err
	}
	return o.write(e)
}

// write stores an entry without counting it against the limit, which a rewrite
// of an existing file must not.
func (o Outbox) write(e Entry) error {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("notify: encode event: %w", err)
	}
	if err := o.FS.WriteFile(o.path(e.ID), data, o.Cfg.Files.FileMode); err != nil {
		return fmt.Errorf("notify: write event: %w", err)
	}
	return nil
}

// makeRoom removes the oldest files until one more fits.
func (o Outbox) makeRoom(id string) error {
	names, err := o.names()
	if err != nil {
		return err
	}
	if slices.Contains(names, id+fileExt) {
		return nil
	}
	for len(names) >= o.Cfg.Limits.OutboxFiles {
		if err := o.FS.Remove(filepath.Join(o.Dir, names[0])); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("notify: drop the oldest event: %w", err)
		}
		names = names[1:]
	}
	return nil
}

func (o Outbox) path(id string) string { return filepath.Join(o.Dir, id+fileExt) }

// names lists the event files, oldest first. Other names are ignored, so a
// temporary file of an interrupted write is never mistaken for an event.
func (o Outbox) names() ([]string, error) {
	entries, err := o.FS.ReadDir(o.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("notify: list the outbox: %w", err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), fileExt) && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// Listing is what a flush finds: the valid entries, oldest first, and how many
// files were not valid and were removed.
type Listing struct {
	Entries []Entry
	Invalid int
}

// List reads every file. A file that does not parse is removed and counted, so
// one bad file cannot stop the others for ever.
func (o Outbox) List() (Listing, error) {
	names, err := o.names()
	if err != nil {
		return Listing{}, err
	}
	var l Listing
	for _, n := range names {
		data, rerr := o.FS.ReadFile(filepath.Join(o.Dir, n))
		if errors.Is(rerr, fs.ErrNotExist) {
			continue
		}
		e, perr := ParseEntry(o.Cfg, n, data)
		if rerr != nil || perr != nil {
			l.Invalid++
			_ = o.FS.Remove(filepath.Join(o.Dir, n))
			continue
		}
		l.Entries = append(l.Entries, e)
	}
	return l, nil
}

// Update rewrites an entry after a flush changed it.
func (o Outbox) Update(e Entry) error { return o.write(e) }

// Remove deletes an entry. A file that is gone already is not an error.
func (o Outbox) Remove(id string) error {
	if err := o.FS.Remove(o.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("notify: remove event: %w", err)
	}
	return nil
}

// Len counts the event files.
func (o Outbox) Len() (int, error) {
	names, err := o.names()
	return len(names), err
}
