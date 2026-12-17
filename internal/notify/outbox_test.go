package notify

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

func TestOutboxAddWritesPrivateFile(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.queue(KindAskWaiting, "bash.rm", "app")
	names := w.fs.names(w.dir + "/outbox")
	if len(names) != 1 || !strings.HasSuffix(names[0], ".json") {
		t.Fatalf("files: %v", names)
	}
	info, _ := w.fs.Stat(w.dir + "/outbox/" + names[0])
	if info.Mode() != w.cfg.Files.FileMode {
		t.Errorf("mode = %v", info.Mode())
	}
	l, err := w.outbox().List()
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Rule != "bash.rm" || l.Invalid != 0 {
		t.Errorf("list = %+v, %v", l, err)
	}
}

func TestOutboxDropsTheOldestAtTheLimit(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.cfg.Limits.OutboxFiles = 3
	var first string
	for i := range 5 {
		w.clk.Advance(time.Second)
		w.queue(KindAskWaiting, "r", "p")
		if i == 0 {
			first = w.fs.names(w.dir + "/outbox")[0]
		}
	}
	names := w.fs.names(w.dir + "/outbox")
	if len(names) != 3 {
		t.Fatalf("kept %d files", len(names))
	}
	for _, n := range names {
		if n == first {
			t.Error("the oldest file survived")
		}
	}
}

func TestOutboxListRemovesInvalidFiles(t *testing.T) {
	w := newWorld(t, oneChannel)
	w.queue(KindAskWaiting, "r", "p")
	_ = w.fs.WriteFile(w.dir+"/outbox/000000000001-00000001.json", []byte(`{"kind":"rm -rf /"}`), 0o600)
	_ = w.fs.WriteFile(w.dir+"/outbox/.tmp-123", []byte("half a write"), 0o600)
	l, err := w.outbox().List()
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries) != 1 || l.Invalid != 1 {
		t.Errorf("entries %d invalid %d", len(l.Entries), l.Invalid)
	}
	if got := w.fs.names(w.dir + "/outbox"); len(got) != 2 {
		t.Errorf("files after list: %v (the invalid one goes, the temporary file is left alone)", got)
	}
}

func TestOutboxMissingDirectoryIsEmpty(t *testing.T) {
	w := newWorld(t, oneChannel)
	n, err := w.outbox().Len()
	if err != nil || n != 0 {
		t.Errorf("len = %d, %v", n, err)
	}
	if err := w.outbox().Remove("000000000001-00000001"); err != nil {
		t.Errorf("remove of a missing file: %v", err)
	}
}

// failingFS fails the writes, like a full disk.
type failingFS struct {
	*memFS
	err error
}

func (f failingFS) WriteFile(string, []byte, fs.FileMode) error { return f.err }

func TestOutboxAddReportsAWriteFailure(t *testing.T) {
	w := newWorld(t, oneChannel)
	boom := errors.New("disk full")
	box := w.outbox()
	box.FS = failingFS{memFS: w.fs, err: boom}
	if err := box.Add(KindAskWaiting, "r", "p"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}
