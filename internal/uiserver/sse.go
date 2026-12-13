package uiserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// events is the live feed: server-sent events over a plain GET with the
// session cookie. The gate has checked the Origin like for every request.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	feed, err := s.opt.Reads.Subscribe(r.Context())
	if err != nil {
		s.writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()
	ping := time.NewTicker(secs(s.opt.Config.SSE.PingSeconds))
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if writeFrame(w, rc, "ping", []byte("{}")) != nil {
				return
			}
		case m, ok := <-feed:
			if !ok || writeMessage(w, rc, m) != nil {
				return
			}
		}
	}
}

func writeMessage(w http.ResponseWriter, rc *http.ResponseController, m uiapi.LiveMessage) error {
	name, payload := "audit", any(m.Event)
	if m.Status != nil {
		name, payload = "status", m.Status
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("uiserver: live message: %w", err)
	}
	return writeFrame(w, rc, name, data)
}

func writeFrame(w http.ResponseWriter, rc *http.ResponseController, name string, data []byte) error {
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return fmt.Errorf("uiserver: live frame: %w", err)
	}
	if err := rc.Flush(); err != nil {
		return fmt.Errorf("uiserver: live flush: %w", err)
	}
	return nil
}
