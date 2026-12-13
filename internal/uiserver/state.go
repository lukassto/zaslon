package uiserver

import (
	"io"
	"sync"
	"time"

	"github.com/lukassto/zaslon/internal/uiapi"
)

// ticket is a one-use launch ticket.
type ticket struct {
	value   string
	expires time.Time
}

// session is one browser session.
type session struct {
	id      string
	csrf    string
	armed   bool
	grace   *uiapi.Grace
	created time.Time
}

// state holds what the server remembers in memory: the open tickets, the
// sessions, the failure count and the time of the last request. Nothing of it
// is written to disk.
type state struct {
	cfg  Config
	now  func() time.Time
	rand io.Reader

	mu       sync.Mutex
	tickets  map[string]ticket
	sessions map[string]*session
	failures int
	last     time.Time
}

func newState(cfg Config, now func() time.Time, r io.Reader) *state {
	return &state{cfg: cfg, now: now, rand: r, tickets: map[string]ticket{}, sessions: map[string]*session{}, last: now()}
}

// NewTicket makes a ticket that is good once and for ttl.
func (s *state) newTicket(ttl time.Duration) (string, error) {
	v, err := randomToken(s.rand, s.cfg.Ticket.Bytes)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, t := range s.tickets {
		if now.After(t.expires) {
			delete(s.tickets, k)
		}
	}
	s.tickets[v] = ticket{value: v, expires: now.Add(ttl)}
	return v, nil
}

// locked reports whether too many wrong tickets or cookies were seen.
func (s *state) locked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failures >= s.cfg.Session.MaxFailures
}

func (s *state) fail() {
	s.mu.Lock()
	s.failures++
	s.mu.Unlock()
}

// exchange trades a ticket for a new session. A ticket works once: it is
// removed before anything else, expired or not.
func (s *state) exchange(value string) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *ticket
	for k, t := range s.tickets {
		if equal(k, value) {
			cp := t
			found = &cp
			delete(s.tickets, k)
		}
	}
	if found == nil || s.now().After(found.expires) || len(s.sessions) >= s.cfg.Session.MaxSessions {
		s.failures++
		return nil, false
	}
	id, e1 := randomToken(s.rand, s.cfg.Session.Bytes)
	csrf, e2 := randomToken(s.rand, s.cfg.Session.Bytes)
	if e1 != nil || e2 != nil {
		return nil, false
	}
	sess := &session{id: id, csrf: csrf, created: s.now()}
	s.sessions[id] = sess
	s.last = s.now()
	return sess, true
}

// lookup finds the session of a cookie value and counts a miss as a failure.
func (s *state) lookup(id string) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.sessions {
		if equal(k, id) {
			return v, true
		}
	}
	s.failures++
	return nil, false
}

// touch records activity for the idle timer.
func (s *state) touch() {
	s.mu.Lock()
	s.last = s.now()
	s.mu.Unlock()
}

// idleFor is how long no authenticated request was seen.
func (s *state) idleFor() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Sub(s.last)
}

// arm switches changes on or off for a session. Switching off also forgets
// the grace token.
func (s *state) arm(sess *session, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess.armed = on
	if !on {
		sess.grace = nil
	}
}

func (s *state) armed(sess *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sess.armed
}

// actor is the identity a change runs under. The grace pointer is shared with
// the session, so a window the backend opens stays with the session.
func (s *state) actor(sess *session) *uiapi.Actor {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.grace == nil {
		sess.grace = &uiapi.Grace{}
	}
	return &uiapi.Actor{Session: sess.id[:8], Grace: sess.grace}
}

// graceExpires reports the end of the presence window of a session, if open.
func (s *state) graceExpires(sess *session) *time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess.grace == nil {
		return nil
	}
	token, exp := sess.grace.Get()
	if token == "" || !s.now().Before(exp) {
		return nil
	}
	return &exp
}
