package uiserver

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// Options are what a Server needs from the outside.
type Options struct {
	Config  Config
	Reads   uiapi.Reads
	Writes  uiapi.Writes
	Static  fs.FS
	Version string
	// Port is the port to try first, inside the configured range. 0, a port outside
	// the range or a taken one means a random free port of the range.
	Port int
	// Idle overrides the idle time of the configuration when it is above zero.
	Idle time.Duration
	Now  func() time.Time
	Rand io.Reader
	// Log receives route, status and duration of requests, never a query string.
	Log func(event string, kv ...any)
	// OnLaunch is called after a ticket was traded for a session, so the file that
	// opened the browser can be removed.
	OnLaunch func()
}

// Server is the dashboard server.
type Server struct {
	opt      Options
	st       *state
	contract *uiapi.Contract
	listener net.Listener
	port     int
	started  time.Time
	secret   string // the control secret of this instance, see control.go
	mux      *mux
}

// New builds a server. It does not listen yet.
func New(opt Options) (*Server, error) {
	if opt.Now == nil {
		return nil, errors.New("uiserver: a clock is required")
	}
	if opt.Rand == nil {
		opt.Rand = rand.Reader
	}
	if opt.Log == nil {
		opt.Log = func(string, ...any) {}
	}
	if err := opt.Config.Validate(); err != nil {
		return nil, err
	}
	if opt.Reads == nil || opt.Writes == nil || opt.Static == nil {
		return nil, errors.New("uiserver: reads, writes and static files are required")
	}
	contract, err := uiapi.LoadContract()
	if err != nil {
		return nil, err
	}
	secret, err := randomToken(opt.Rand, opt.Config.Control.SecretBytes)
	if err != nil {
		return nil, err
	}
	s := &Server{opt: opt, st: newState(opt.Config, opt.Now, opt.Rand), contract: contract, port: opt.Port, started: opt.Now(), secret: secret}
	s.st.idle = s.idleLimit()
	s.mux = s.routes()
	return s, nil
}

// Listen takes a port on 127.0.0.1: the requested one, else a random free one
// from the configured range.
func (s *Server) Listen(ctx context.Context) error {
	n := s.opt.Config.Network
	var lc net.ListenConfig
	try := func(port int) bool {
		l, err := lc.Listen(ctx, "tcp4", net.JoinHostPort(n.Bind, strconv.Itoa(port)))
		if err != nil {
			return false
		}
		s.listener, s.port = l, port
		return true
	}
	if s.opt.Port >= n.PortMin && s.opt.Port <= n.PortMax && try(s.opt.Port) {
		return nil
	}
	span := big.NewInt(int64(n.PortMax - n.PortMin + 1))
	for i := 0; i < n.PortTries; i++ {
		off, err := rand.Int(s.opt.Rand, span)
		if err != nil {
			return fmt.Errorf("uiserver: random port: %w", err)
		}
		if try(n.PortMin + int(off.Int64())) {
			return nil
		}
	}
	return fmt.Errorf("uiserver: no free port between %d and %d", n.PortMin, n.PortMax)
}

// Port returns the port in use, 0 before Listen.
func (s *Server) Port() int { return s.port }

// Secret is the control secret that a second `zaslon ui` needs to ask for a link.
func (s *Server) Secret() string { return s.secret }

// Origin is the address of the dashboard as the owner opens it.
func (s *Server) Origin() string {
	return "http://" + net.JoinHostPort(s.opt.Config.Network.Bind, strconv.Itoa(s.port))
}

// NewTicket makes a launch ticket and returns the link that exchanges it.
func (s *Server) NewTicket(ttl time.Duration) (string, error) {
	t, err := s.st.newTicket(ttl)
	if err != nil {
		return "", err
	}
	return s.Origin() + "/?t=" + t, nil
}

// LaunchTTL is the lifetime of the first link.
func (s *Server) LaunchTTL() time.Duration { return secs(s.opt.Config.Ticket.TTLSeconds) }

// RefreshTTL is the lifetime of a link that a second start asks for.
func (s *Server) RefreshTTL() time.Duration { return secs(s.opt.Config.Ticket.RefreshTTLSeconds) }

// Serve runs until ctx ends or the server has been idle for the idle time.
// It returns nil after a clean stop.
func (s *Server) Serve(ctx context.Context) error {
	if s.listener == nil {
		return errors.New("uiserver: Serve before Listen")
	}
	lim := s.opt.Config.Limits
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: secs(lim.ReadHeaderSeconds),
		ReadTimeout:       secs(lim.ReadSeconds),
		IdleTimeout:       secs(lim.IdleSeconds),
	}
	idle := s.idleLimit()
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(s.listener) }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-errc:
			return err
		case <-ctx.Done():
			return s.shutdown(ctx, srv)
		case <-tick.C:
			if s.st.idleFor() >= idle {
				s.opt.Log("idle_shutdown")
				return s.shutdown(ctx, srv)
			}
		}
	}
}

func (s *Server) idleLimit() time.Duration {
	if s.opt.Idle > 0 {
		return s.opt.Idle
	}
	return time.Duration(s.opt.Config.Session.IdleMinutes) * time.Minute
}

func (s *Server) shutdown(parent context.Context, srv *http.Server) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), secs(s.opt.Config.Limits.ShutdownSeconds))
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("uiserver: shutdown: %w", err)
	}
	return nil
}
