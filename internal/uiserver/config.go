package uiserver

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data/uiserver.yaml
var configYAML []byte

// Config is data/uiserver.yaml.
type Config struct {
	Version int `yaml:"version"`
	Network struct {
		Bind      string `yaml:"bind"`
		PortMin   int    `yaml:"port_min"`
		PortMax   int    `yaml:"port_max"`
		PortTries int    `yaml:"port_tries"`
	} `yaml:"network"`
	Ticket struct {
		TTLSeconds        int `yaml:"ttl_seconds"`
		RefreshTTLSeconds int `yaml:"refresh_ttl_seconds"`
		Bytes             int `yaml:"bytes"`
	} `yaml:"ticket"`
	Session struct {
		Cookie      string `yaml:"cookie"`
		Bytes       int    `yaml:"bytes"`
		IdleMinutes int    `yaml:"idle_minutes"`
		MaxFailures int    `yaml:"max_failures"`
		// FailureWindowSeconds is how long a wrong guess counts.
		FailureWindowSeconds int `yaml:"failure_window_seconds"`
		MaxSessions          int `yaml:"max_sessions"`
	} `yaml:"session"`
	Limits struct {
		MaxBodyBytes       int64 `yaml:"max_body_bytes"`
		MaxLogoBytes       int64 `yaml:"max_logo_bytes"`
		ReadHeaderSeconds  int   `yaml:"read_header_timeout_seconds"`
		ReadSeconds        int   `yaml:"read_timeout_seconds"`
		IdleSeconds        int   `yaml:"idle_timeout_seconds"`
		ShutdownSeconds    int   `yaml:"shutdown_seconds"`
		RequestTimeoutSecs int   `yaml:"request_timeout_seconds"`
	} `yaml:"limits"`
	SSE struct {
		PingSeconds int `yaml:"ping_seconds"`
		Buffer      int `yaml:"buffer"`
	} `yaml:"sse"`
	Files struct {
		Instance     string `yaml:"instance"`
		LaunchPrefix string `yaml:"launch_prefix"`
	} `yaml:"files"`
	Headers struct {
		CSP                string `yaml:"csp"`
		ReferrerPolicy     string `yaml:"referrer_policy"`
		CORP               string `yaml:"corp"`
		ContentTypeOptions string `yaml:"content_type_options"`
		CacheControl       string `yaml:"cache_control"`
	} `yaml:"headers"`
	Static struct {
		Hidden []string `yaml:"hidden"`
		Index  string   `yaml:"index"`
	} `yaml:"static"`
	Messages struct {
		Draft string `yaml:"draft"`
	} `yaml:"messages"`
	Control ControlConfig `yaml:"control"`
}

// ControlConfig is the control endpoint a second `zaslon ui` uses.
type ControlConfig struct {
	Header string `yaml:"header"`
	// NonceHeader carries a random value of the caller. The server answers with
	// a proof over it, made with the control secret, so the caller can tell the
	// real server from another program that listens on the recorded port.
	NonceHeader string `yaml:"nonce_header"`
	Path        string `yaml:"path"`
	SecretBytes int    `yaml:"secret_bytes"`
}

// DefaultConfig decodes the embedded configuration.
func DefaultConfig() (Config, error) { return ParseConfig(configYAML) }

// ParseConfig decodes strictly and validates.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("uiserver: decode config: %w", err)
	}
	return c, c.Validate()
}

// Validate rejects a configuration that would weaken the server.
func (c Config) Validate() error {
	checks := []struct {
		bad bool
		msg string
	}{
		{c.Version != 1, "config version must be 1"},
		{c.Network.Bind != "127.0.0.1", "the server binds 127.0.0.1 and nothing else"},
		{c.portsBad(), "port range is inconsistent"},
		{c.Ticket.TTLSeconds < 1 || c.Ticket.RefreshTTLSeconds < 1 || c.Ticket.Bytes < 16, "ticket settings are too weak"},
		{c.sessionBad(), "session settings are incomplete"},
		{c.limitsBad(), "limits are incomplete"},
		{c.SSE.PingSeconds < 1 || c.SSE.Buffer < 1, "live feed settings are incomplete"},
		{c.Headers.CSP == "" || c.Headers.CacheControl == "", "security headers are missing"},
		{c.staticBad(), "static or control settings are incomplete"},
	}
	for _, ch := range checks {
		if ch.bad {
			return errors.New("uiserver: " + ch.msg)
		}
	}
	return nil
}

func (c Config) staticBad() bool {
	return len(c.Static.Hidden) == 0 || c.Static.Index == "" ||
		c.Control.Header == "" || c.Control.NonceHeader == "" || c.Control.Path == "" || c.Control.SecretBytes < 16
}

func (c Config) portsBad() bool {
	n := c.Network
	// One block of 100 ports, so that the selfprotect rule can name it with ??.
	return n.PortMin < 1024 || n.PortMin%100 != 0 || n.PortMax != n.PortMin+99 || n.PortMax > 65535 || n.PortTries < 1
}

func (c Config) sessionBad() bool {
	s := c.Session
	return s.Bytes < 16 || s.IdleMinutes < 1 || s.MaxFailures < 1 || s.FailureWindowSeconds < 1 || s.MaxSessions < 1 || s.Cookie == ""
}

func (c Config) limitsBad() bool {
	l := c.Limits
	return l.MaxBodyBytes < 1 || l.MaxLogoBytes < 1 || c.Messages.Draft == "" || l.ReadHeaderSeconds < 1 || l.ShutdownSeconds < 1 || l.RequestTimeoutSecs < 1
}

func secs(n int) time.Duration { return time.Duration(n) * time.Second }
