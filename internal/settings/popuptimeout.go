package settings

import (
	"slices"
	"time"
)

// PopupTimeout is the shortest timeout of the popup hook across the settings
// sources, the time after which the host ends it. ok is false when the hook is
// not registered or no registration sets a timeout.
func (c *Config) PopupTimeout(sources []Source) (timeout time.Duration, ok bool) {
	for _, src := range sources {
		for _, d := range c.popupTimeouts(src) {
			if !ok || d < timeout {
				timeout, ok = d, true
			}
		}
	}
	return timeout, ok
}

// popupTimeouts are the timeouts the popup hook entries of one source set.
func (c *Config) popupTimeouts(src Source) []time.Duration {
	if !src.Exists() {
		return nil
	}
	sum, err := c.Inspect(src.Data)
	if err != nil {
		return nil
	}
	var out []time.Duration
	for _, h := range sum.Hooks {
		if h.Event == c.Hook.Popup.Event && h.Timeout != nil && *h.Timeout > 0 && c.isPopupCommand(h) {
			out = append(out, time.Duration(*h.Timeout*float64(time.Second)))
		}
	}
	return out
}

// isPopupCommand recognises "<zaslon> popup hook" in shell and exec form.
func (c *Config) isPopupCommand(h HookEntry) bool {
	words := splitCommand(h.Command)
	if len(h.Args) > 0 {
		words = append([]string{h.Command}, h.Args...)
	}
	if len(words) != 1+len(c.Hook.Popup.Words) || !slices.Contains(c.Hook.BinaryNames, baseName(words[0])) {
		return false
	}
	return slices.Equal(words[1:], c.Hook.Popup.Words)
}
