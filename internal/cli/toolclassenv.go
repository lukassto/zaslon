package cli

import (
	"path/filepath"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/toolclass"
)

// toolClassStore opens the file of tool classifications in the state directory.
func (s shared) toolClassStore(c config.Config, tc toolclass.Config) (*toolclass.Store, error) {
	dir, err := s.stateDir(c)
	if err != nil {
		return nil, err
	}
	return toolclass.Open(s.FS, filepath.Join(dir, tc.FileName), tc), nil
}

// hookToolClasses wires the classifications into the evaluator of the hook.
// Failing to load them leaves every unlisted tool at its ask.
func (s shared) hookToolClasses(c config.Config) *app.ToolClasses {
	tc, err := toolclass.DefaultConfig()
	if err != nil {
		return nil
	}
	store, err := s.toolClassStore(c, tc)
	if err != nil {
		return nil
	}
	return &app.ToolClasses{Config: tc, Source: store}
}
