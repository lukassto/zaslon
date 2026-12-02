package audit

import (
	"errors"

	"github.com/lukassto/zaslon/internal/taint/system"
)

func takeLock(locker Locker, path string) (func(), error) {
	unlock, err := locker.Lock(path)
	if err == nil {
		return unlock, nil
	}
	if errors.Is(err, system.ErrTimeout) {
		return nil, ErrLockTimeout
	}
	return nil, wrap("lock", err)
}
