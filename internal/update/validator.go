package update

import (
	"runtime"
	"time"

	"github.com/lukassto/zaslon/internal/osfs"
	"github.com/lukassto/zaslon/internal/settings"
)

// SettingsValidator applies the rules that decide which hook binary Zaslon
// accepts (absolute, executable, not group or world writable, directory not
// writable by others, not inside the project directory), so an update only
// touches a binary the guard itself would trust. It checks the real disk.
// internal/settings and internal/osfs are below this package, and the layer
// matrix allows both.
type SettingsValidator struct{}

// Validate implements BinaryValidator.
func (SettingsValidator) Validate(path, projectDir string) error {
	m, err := settings.NewManager(osfs.FS{}, noClock)
	if err != nil {
		return newErr(ErrTargetUnsafe, "error.target_unsafe", "detail", err.Error())
	}
	m.GOOS = runtime.GOOS
	if err := m.ValidateBinary(path, projectDir); err != nil {
		return newErr(ErrTargetUnsafe, "error.target_unsafe", "detail", err.Error())
	}
	return nil
}

// noClock is the clock of a manager that never writes. ValidateBinary only
// reads, and only the backup names of a write use the time.
func noClock() time.Time { return time.Time{} }
