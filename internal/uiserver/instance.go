package uiserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

// Instance is the record of a running server, in a file only the user can
// read. The control secret in it lets a second `zaslon ui` ask the running
// server for a fresh link. The file holds no ticket and no cookie.
type Instance struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Secret  string `json:"secret"`
	Version string `json:"version"`
}

// WriteInstance records the running server.
func WriteInstance(path string, in Instance) error {
	raw, err := json.Marshal(in) //nolint:gosec // G117: the secret is meant for this file, which only the user can read
	if err != nil {
		return fmt.Errorf("uiserver: instance record: %w", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		return fmt.Errorf("uiserver: instance record: %w", err)
	}
	return nil
}

// RemoveInstance deletes the record at a clean stop.
func RemoveInstance(path string) { _ = os.Remove(path) }

// ReadInstance reads the record, ok false for none or an unreadable one.
func ReadInstance(path string) (Instance, bool) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the path comes from the composition root
	if err != nil {
		return Instance{}, false
	}
	var in Instance
	return in, json.Unmarshal(raw, &in) == nil && in.Port > 0 && in.Secret != ""
}

// ErrNoServer says that nothing answered on the recorded port: the record is
// stale, for example after a crash.
var ErrNoServer = errors.New("uiserver: no server answers on the recorded port")

// linkShape is the only link the control endpoint may hand out: the address of
// the recorded port with a hex ticket. Anything else is never opened.
func linkShape(port int) *regexp.Regexp {
	return regexp.MustCompile(`^http://127\.0\.0\.1:` + strconv.Itoa(port) + `/\?t=[0-9a-f]{32,128}$`)
}

// AskForLink asks the running server for a fresh link. The reply must carry the
// proof over a fresh nonce, which only the process that holds the control
// secret can make, and the link must have the shape of a launch link of the
// recorded port. Otherwise a stale record, with another program on the port,
// could choose the address that the browser opens. ErrNoServer means the
// record is stale.
func AskForLink(ctx context.Context, in Instance, ctl ControlConfig) (string, error) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(in.Port))
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	nonce, err := randomToken(rand.Reader, 16)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+addr+ctl.Path, bytes.NewReader(nil))
	if err != nil {
		return "", fmt.Errorf("uiserver: control request: %w", err)
	}
	req.Header.Set(ctl.Header, in.Secret)
	req.Header.Set(ctl.NonceHeader, nonce)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoServer, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("uiserver: the running server refused the request")
	}
	var reply ControlReply
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&reply); err != nil || reply.Link == "" {
		return "", errors.New("uiserver: the running server sent no link")
	}
	if !equal(reply.Proof, controlProof(in.Secret, nonce, reply.Link)) || !linkShape(in.Port).MatchString(reply.Link) {
		return "", errors.New("uiserver: the answer on the recorded port is not from the dashboard")
	}
	return reply.Link, nil
}
