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

// session is one browser session. The cookie value (id) alone grants nothing
// on the API: the page also needs the key, which only the ticket exchange
// hands out and which the cookie jar never holds. Another local web app on
// 127.0.0.1 is sent the cookie by the browser (cookies ignore the port), but it
// cannot read the key from the page of this origin.
type session struct {
	id      string
	key     string
	armed   bool
	grace   *uiapi.Grace
	created time.Time
	seen    time.Time
}

// state holds what the server remembers in memory: the open tickets, the
// sessions, the recent failed guesses and the time of the last request.
// Nothing of it is written to disk.
type state struct {
	cfg  Config
	now  func() time.Time
	rand io.Reader

	// idle ends a session that was not used for this long.
	idle time.Duration

	mu       sync.Mutex
	tickets  map[string]ticket
	sessions map[string]*session
	failures []time.Time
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

// throttled reports whether too many wrong guesses of a ticket or the control
// secret were seen within the window. The window slides, so the state heals
// without a restart. It never blocks a request that carries a valid session or
// a valid ticket: anyone who can reach the port can send wrong guesses (a web
// page needs only an image tag), so a lock that also stopped valid credentials
// would let a stranger take the dashboard away from its owner.
func (s *state) throttled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recentFailures() >= s.cfg.Session.MaxFailures
}

// recentFailures drops the guesses that left the window and counts the rest.
// The caller holds the lock.
func (s *state) recentFailures() int {
	cut := s.now().Add(-secs(s.cfg.Session.FailureWindowSeconds))
	kept := s.failures[:0]
	for _, t := range s.failures {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	s.failures = kept
	return len(kept)
}

// failLocked records one wrong guess, the list is capped at the threshold.
func (s *state) failLocked() {
	if s.recentFailures() < s.cfg.Session.MaxFailures {
		s.failures = append(s.failures, s.now())
	}
}

// fail records a wrong guess of the control secret.
func (s *state) fail() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failLocked()
}

// exchange trades a ticket for a new session. A ticket works once: it is
// removed before anything else, expired or not. limited is true when the value
// is no open ticket and the server is throttled: the guess is refused without
// being counted again. A valid ticket is never limited. When the table of
// sessions is full the session unused for the longest time makes room, which
// is safe because only a valid ticket gets here.
func (s *state) exchange(value string) (sess *session, ok, limited bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var found *ticket
	for k, t := range s.tickets {
		if equal(k, value) {
			cp := t
			found = &cp
			delete(s.tickets, k)
		}
	}
	if found == nil {
		if s.recentFailures() >= s.cfg.Session.MaxFailures {
			return nil, false, true
		}
		s.failLocked()
		return nil, false, false
	}
	if now.After(found.expires) {
		return nil, false, false
	}
	s.dropIdle(now)
	for len(s.sessions) >= s.cfg.Session.MaxSessions {
		s.evictOldest()
	}
	id, e1 := randomToken(s.rand, s.cfg.Session.Bytes)
	key, e2 := randomToken(s.rand, s.cfg.Session.Bytes)
	if e1 != nil || e2 != nil {
		return nil, false, false
	}
	sess = &session{id: id, key: key, created: now, seen: now}
	s.sessions[id] = sess
	s.last = now
	return sess, true, false
}

// dropIdle forgets the sessions that were not used for the idle time. The
// caller holds the lock.
func (s *state) dropIdle(now time.Time) {
	for k, v := range s.sessions {
		if s.idle > 0 && now.Sub(v.seen) >= s.idle {
			delete(s.sessions, k)
		}
	}
}

// evictOldest removes the session that was used longest ago. The caller holds
// the lock.
func (s *state) evictOldest() {
	var oldest string
	var at time.Time
	for k, v := range s.sessions {
		if oldest == "" || v.seen.Before(at) {
			oldest, at = k, v.seen
		}
	}
	delete(s.sessions, oldest)
}

// lookup finds the session of a cookie value. An idle session is forgotten. A
// miss is not counted: a browser that still holds the cookie of an earlier
// server run is no attacker, and a cookie cannot be guessed.
func (s *state) lookup(id string) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropIdle(s.now())
	for k, v := range s.sessions {
		if equal(k, id) {
			return v, true
		}
	}
	return nil, false
}

// touch records activity of a session for the idle timers.
func (s *state) touch(sess *session) {
	s.mu.Lock()
	s.last = s.now()
	sess.seen = s.last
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
