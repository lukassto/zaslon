//go:build !zaslon_e2e

package cli

// popupOverrides returns nothing in a normal build: the popup always uses
// /usr/bin/osascript, /usr/bin/afplay and the state directory below the config
// root, whatever the environment says.
func popupOverrides(func(string) string) (state, osascript, afplay string) {
	return "", "", ""
}
