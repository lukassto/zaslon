package update

import (
	"io"
	"strconv"
)

// readCapped reads a whole file and refuses more than limit bytes.
func readCapped(fsys FS, name string, limit int64) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, newErr(err, "error.stage_failed")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, newErr(err, "error.stage_failed")
	}
	if int64(len(data)) > limit {
		return nil, newErr(ErrTooLarge, "error.too_large", "limit", strconv.FormatInt(limit, 10))
	}
	return data, nil
}
