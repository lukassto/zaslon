package uilog

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

// Rotator is a file that moves aside when it grows past a size: log, log.1,
// log.2 and so on, keeping Keep old files.
type Rotator struct {
	mu   sync.Mutex
	path string
	cfg  Config
	f    *os.File
	size int64
}

// NewRotator opens or creates the file with the configured mode.
func NewRotator(path string, cfg Config) (*Rotator, error) {
	r := &Rotator{path: path, cfg: cfg}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Rotator) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, r.cfg.FileMode)
	if err != nil {
		return fmt.Errorf("uilog: open %s: %w", r.path, err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("uilog: stat: %w", err)
	}
	r.f, r.size = f, fi.Size()
	return nil
}

// Write appends p and rotates first when it would not fit. A failed write is
// returned to slog, which drops it: a log must never stop the dashboard.
func (r *Rotator) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return 0, os.ErrClosed
	}
	if r.size > 0 && r.size+int64(len(p)) > r.cfg.MaxBytes {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	if err != nil {
		return n, fmt.Errorf("uilog: write: %w", err)
	}
	return n, nil
}

func (r *Rotator) rotate() error {
	if err := r.f.Close(); err != nil {
		return fmt.Errorf("uilog: close: %w", err)
	}
	r.f = nil
	_ = os.Remove(r.path + "." + strconv.Itoa(r.cfg.Keep))
	for i := r.cfg.Keep - 1; i >= 1; i-- {
		_ = os.Rename(r.path+"."+strconv.Itoa(i), r.path+"."+strconv.Itoa(i+1))
	}
	if err := os.Rename(r.path, r.path+".1"); err != nil {
		return fmt.Errorf("uilog: rotate: %w", err)
	}
	return r.open()
}

// Close closes the file.
func (r *Rotator) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	if err != nil {
		return fmt.Errorf("uilog: close: %w", err)
	}
	return nil
}
