//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package osdisk

import (
	"errors"
	"io/fs"
	"testing"
)

func TestLockBusy(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"exists", fs.ErrExist, true},
		{"access denied while the holder deletes", fs.ErrPermission, true},
		{"wrapped permission", &fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}, true},
		{"missing directory", fs.ErrNotExist, false},
		{"other", errors.New("disk on fire"), false},
	} {
		if got := lockBusy(tc.err); got != tc.want {
			t.Errorf("%s: lockBusy = %v, want %v", tc.name, got, tc.want)
		}
	}
}
