package main

import (
	"github.com/lukassto/zaslon/internal/notify"
	"github.com/lukassto/zaslon/internal/notifysend"
)

// newNotifyTransport is the real transport of the remote notifications. Like
// the update client it lives below the composition root only, the hook never
// reaches it.
func newNotifyTransport() notify.Transport {
	cfg, err := notifysend.DefaultConfig()
	if err != nil {
		return nil // the embedded file is checked by a test, a nil transport only turns the network channels off
	}
	return notifysend.New(cfg, notifysend.NewClient(nil))
}
