package assets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestEmbeddedFilesArePresent(t *testing.T) {
	files := map[string][]byte{
		"dialog.js": DialogJS, "tokens.toml": TokensTOML, "messages.toml": MessagesTOML,
		"config.toml": ConfigTOML, "zaslon-mark.svg": MarkSVG, "sounds/klar.wav": KlarWAV,
	}
	for name, data := range files {
		if len(data) < 100 {
			t.Errorf("%s is missing or nearly empty (%d bytes)", name, len(data))
		}
	}
}

// The window script, the mark and the sound are approved and frozen. A change
// to one of them is a change of the approved popup and needs a new approval,
// so these hashes must be updated on purpose, never to make a test pass. The dialog.js hash
// last changed for the approved summary of a long command (approved by the owner (popup summary variant A), 2026-12-20): a header line says what the command does, the code box is folded to the lines that matter, and "Show all" opens every line. The timing now reads the uptime clock instead of the wall clock (no change to what is drawn). Before it, the approved arming animation (owner approval 2026-12-18) was the last change. The drawn window is otherwise unchanged.
func TestApprovedFilesAreUnchanged(t *testing.T) {
	want := map[string]struct {
		data []byte
		hash string
	}{
		"dialog.js":       {DialogJS, "1539fc74574f85188ab1f3a01055fb30653b8b2e0efe53e88957b89d9bc033ec"},
		"zaslon-mark.svg": {MarkSVG, "e9425c917ac3875a7b4578edb3fac3a79123b070df89964dc6171c2808d798c8"},
		"sounds/klar.wav": {KlarWAV, "549042e1bba67a6d4a17d81a6b7f63da88a5c63fcf2cda0503024ef9004d3854"},
	}
	for name, w := range want {
		if got := sum(w.data); got != w.hash {
			t.Errorf("%s changed: sha256 %s, approved %s", name, got, w.hash)
		}
	}
}

// A wall clock step (the clock set after a start without a battery, a sync after wake)
// must not end the wait of a window, so the script times itself on the uptime clock.
func TestWindowScriptDoesNotTimeItselfOnTheWallClock(t *testing.T) {
	for _, wall := range []string{"Date.now(", "new Date("} {
		if bytes.Contains(DialogJS, []byte(wall)) {
			t.Errorf("dialog.js uses the wall clock (%s)", wall)
		}
	}
}

func TestEmbeddedTOMLParses(t *testing.T) {
	for name, data := range map[string][]byte{"tokens.toml": TokensTOML, "messages.toml": MessagesTOML, "config.toml": ConfigTOML} {
		var v map[string]any
		if _, err := toml.Decode(string(data), &v); err != nil || len(v) == 0 {
			t.Errorf("%s: %v (%d tables)", name, err, len(v))
		}
	}
}

func TestEmbeddedFilesAreInEnglishAndPlain(t *testing.T) {
	for name, data := range map[string][]byte{"tokens.toml": TokensTOML, "messages.toml": MessagesTOML, "config.toml": ConfigTOML, "dialog.js": DialogJS} {
		for _, dash := range []string{"—", " – "} {
			if bytes.Contains(data, []byte(dash)) {
				t.Errorf("%s contains a dash that reads as machine written", name)
			}
		}
		if bytes.Contains(data, []byte("\r")) || bytes.Contains(data, []byte{0}) {
			t.Errorf("%s contains a carriage return or a null byte", name)
		}
	}
}

func TestTheWindowScriptIsAJXAProgram(t *testing.T) {
	s := string(DialogJS)
	if !strings.Contains(s, "function run(argv)") || !strings.Contains(s, "EVENT_MASK_ALL") {
		t.Error("the script lost its entry point or the event mask fix")
	}
	// The constant may be named in a comment that explains the pitfall, never used.
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "$.NSEventMaskAny") && !strings.HasPrefix(strings.TrimSpace(line), "//") {
			t.Errorf("the script uses NSEventMaskAny: %s", line)
		}
	}
}

func TestTheSoundIsAWaveFileAndIsTheConfiguredDefault(t *testing.T) {
	if len(KlarWAV) < 44 || string(KlarWAV[:4]) != "RIFF" || string(KlarWAV[8:12]) != "WAVE" {
		t.Error("klar.wav is not a RIFF WAVE file")
	}
	if SoundDefault != "sounds/klar.wav" || !strings.Contains(string(TokensTOML), `files = ["`+SoundDefault+`"]`) {
		t.Errorf("tokens.toml does not name %s as the default sound", SoundDefault)
	}
}

func TestTheMarkIsAnSVG(t *testing.T) {
	s := string(MarkSVG)
	if !strings.Contains(s, "<svg") || !strings.Contains(s, "</svg>") {
		t.Error("zaslon-mark.svg is not an SVG document")
	}
}
