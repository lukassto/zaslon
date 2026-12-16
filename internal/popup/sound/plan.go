package sound

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lukassto/zaslon/internal/popup/assets"
	"github.com/lukassto/zaslon/internal/popup/look"
	"github.com/lukassto/zaslon/internal/popup/store"
)

// StateFile holds the time of the last popup and the rotation position.
const StateFile = "sound-state.json"

// SystemSounds is where macOS keeps its named sounds.
const SystemSounds = "/System/Library/Sounds"

// Why a popup made no sound. An empty value means it was started.
const (
	SkipGap     = "gap"
	SkipSilent  = "silent"
	SkipMissing = "missing"
	SkipVolume  = "volume_zero"
)

var suffixes = []string{".wav", ".aiff", ".aif", ".caf", ".mp3", ".m4a"} //nolint:gochecknoglobals // read-only table, never modified

// Plan is what the popup that opens now should play, and why it plays nothing.
type Plan struct {
	Name, Path string
	Volume     float64
	Skipped    string
	SinceLast  *float64
}

// Plays says whether the sound is to be played.
func (p Plan) Plays() bool { return p.Skipped == "" }

// Planner remembers when the last popup opened and which sound was played last.
type Planner struct {
	Dir          string
	Sound        look.Sound
	Clock        store.Clock
	SystemSounds string
}

// IsFileName says whether a configured name is a file (it has a slash or a
// known suffix) and not a macOS system sound name.
func IsFileName(name string) bool {
	return name != "" && (strings.Contains(name, "/") || slices.Contains(suffixes, strings.ToLower(filepath.Ext(name))))
}

// File returns the file to play for a configured sound, or "" when there is
// none. A packaged name is written into the state directory first, because
// afplay needs a real path. A system sound name becomes
// /System/Library/Sounds/<name>.aiff. A missing file is silence.
func (p Planner) File(name string) string {
	var path string
	switch {
	case name == "":
		return ""
	case !IsFileName(name):
		path = filepath.Join(p.SystemSounds, name+".aiff")
	case strings.HasPrefix(name, "/"):
		path = name
	case name == assets.SoundDefault:
		path = p.materialise(name, assets.KlarWAV)
	}
	if info, err := os.Stat(path); path != "" && err == nil && info.Mode().IsRegular() {
		return path
	}
	return ""
}

// materialise writes a packaged sound below the state directory, unless the
// same bytes are there already.
func (p Planner) materialise(name string, data []byte) string {
	path := filepath.Join(p.Dir, filepath.FromSlash(name))
	if cur, err := os.ReadFile(path); err == nil && string(cur) == string(data) { //nolint:gosec // fixed name below the state directory
		return path
	}
	if err := store.WriteAtomic(filepath.Dir(path), filepath.Base(path), data); err != nil {
		return ""
	}
	return path
}

func (p Planner) load() (last *float64, index int) {
	data, ok := store.ReadJSON(p.Dir, StateFile)
	if !ok {
		return nil, 0
	}
	if v, isNum := data["last_popup"].(float64); isNum {
		last = &v
	}
	if v, isNum := data["index"].(float64); isNum && v >= 0 {
		index = int(v)
	}
	return last, index
}

// Next returns the sound for the popup that opens now and records the popup
// (best effort). ignoreGap plays even right after another popup.
func (p Planner) Next(ignoreGap bool) Plan {
	s, now := p.Sound, p.Clock()
	last, index := p.load()
	var since *float64
	if last != nil {
		d := now - *last
		since = &d
	}
	quiet := !ignoreGap && s.MinGapSeconds > 0 && since != nil && *since >= 0 && *since <= float64(s.MinGapSeconds)
	chosen := pick(s, index)
	path := p.File(chosen)
	advance := index
	if s.Rotate && !quiet && len(s.Files) > 0 {
		advance++
	}
	_ = store.WriteJSON(p.Dir, StateFile, map[string]any{"last_popup": now, "index": advance})
	plan := Plan{Name: chosen, Path: path, Volume: s.Volume, Skipped: skipReason(s, quiet, chosen, path)}
	if since != nil {
		r := float64(int(*since*10+0.5)) / 10
		plan.SinceLast = &r
	}
	return plan
}

// pick returns the file for the rotation index, or "" when there are none.
func pick(s look.Sound, index int) string {
	switch {
	case len(s.Files) == 0:
		return ""
	case s.Rotate:
		return s.Files[index%len(s.Files)]
	}
	return s.Files[0]
}

func skipReason(s look.Sound, quiet bool, chosen, path string) string {
	switch {
	case quiet:
		return SkipGap
	case !slices.ContainsFunc(s.Files, func(n string) bool { return n != "" }) || chosen == "":
		return SkipSilent
	case path == "":
		return SkipMissing
	case s.Volume <= 0:
		return SkipVolume
	}
	return ""
}
