//go:build zaslon_e2e

package cli

// Environment variables of the end to end test build. They move the popup's
// state and replace the macOS tools, so the tests run without a window or a
// sound. This file is compiled only with the zaslon_e2e build tag, which no
// release build uses.
const (
	envPopupHome      = "ZASLON_POPUP_HOME"
	envPopupOsascript = "ZASLON_POPUP_OSASCRIPT"
	envPopupAfplay    = "ZASLON_POPUP_AFPLAY"
)

func popupOverrides(getenv func(string) string) (state, osascript, afplay string) {
	return getenv(envPopupHome), getenv(envPopupOsascript), getenv(envPopupAfplay)
}
