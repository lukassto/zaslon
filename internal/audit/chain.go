package audit

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// rotated is a file that rotation kept aside: the log path, a dot, the stamp
// and, when rotations collided within one second, a counter.
type rotated struct {
	path string
	at   time.Time
	n    int
}

// RotatedFiles returns the files that rotation kept aside for the log at
// path, oldest first. Files whose name does not have the stamp form are not
// part of the chain and are ignored.
func (c Config) RotatedFiles(path string) ([]string, error) {
	dir, base := filepath.Split(path)
	entries, err := os.ReadDir(filepath.Clean(dir + "."))
	if err != nil {
		if isMissing(err) {
			return nil, nil
		}
		return nil, wrap("list_rotated", err)
	}
	var found []rotated
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), base+".")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		if r, ok := c.parseStamp(rest); ok {
			r.path = filepath.Join(dir, e.Name())
			found = append(found, r)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if !found[i].at.Equal(found[j].at) {
			return found[i].at.Before(found[j].at)
		}
		return found[i].n < found[j].n
	})
	out := make([]string, len(found))
	for i, r := range found {
		out[i] = r.path
	}
	return out, nil
}

func (c Config) parseStamp(s string) (rotated, bool) {
	stamp, count, hasCount := strings.Cut(s, "-")
	at, err := time.Parse(c.Rotation.StampLayout, stamp)
	if err != nil {
		return rotated{}, false
	}
	r := rotated{at: at}
	if hasCount {
		if r.n, err = strconv.Atoi(count); err != nil || r.n < 1 {
			return rotated{}, false
		}
	}
	return r, true
}

// ScanChain walks the rotated files of the log at path, oldest first, and
// then the log itself, as one chain. Every file is checked like
// [Config.ScanFile] does, and the first entry of each file must continue the
// last entry of the file before it. fn sees every valid entry in order and
// never one behind a break. The report counts the entries of all files, so an
// anchor made from it stays valid across a rotation. A rotated file that was
// moved away makes the chain start later, which Report.StartsChain shows.
func (c Config) ScanChain(fsys FS, path string, fn func(Entry)) (Report, error) {
	rotatedFiles, err := c.RotatedFiles(path)
	if err != nil {
		return Report{}, err
	}
	files := append(slices.Clone(rotatedFiles), path)
	total := Report{Files: len(files), OK: true}
	for i, file := range files {
		rep, err := c.scanLinked(fsys, files, i, total.LastHash, fn)
		if err != nil {
			return Report{}, err
		}
		if i == 0 {
			total.StartsChain, total.FirstPrev = rep.StartsChain, rep.FirstPrev
		}
		total.Entries += rep.Entries
		if rep.Entries > 0 {
			total.LastHash = rep.LastHash
		}
		total.Truncated = rep.Truncated
		if !rep.OK {
			total.OK, total.BadLine, total.Problem, total.BadFile = false, rep.BadLine, rep.Problem, file
			return total, nil
		}
	}
	return total, nil
}

// scanLinked reads files[i]. Unless it is the first file, its first entry has
// to continue prev, the last hash of the files before it. Without that link
// no entry of the file reaches fn and the report is broken at line 1.
func (c Config) scanLinked(fsys FS, files []string, i int, prev string, fn func(Entry)) (Report, error) {
	linked, first := true, true
	rep, err := c.ScanFile(fsys, files[i], func(e Entry) {
		if first && i > 0 && prev != "" && e.Prev != prev {
			linked = false
		}
		first = false
		if linked && fn != nil {
			fn(e)
		}
	})
	if err != nil || linked {
		return rep, err
	}
	rep.OK, rep.Entries, rep.BadLine = false, 0, 1
	rep.Problem = msgs().Format("broken_across_files", "previous", files[i-1])
	return rep, nil
}
