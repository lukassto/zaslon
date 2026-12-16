package notify

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Request is an HTTP request in plain data. The channels build it and a
// [Transport] sends it, so everything a channel says is testable without a
// socket and this package needs no network import.
type Request struct {
	Method string
	URL    string
	Header map[string]string
	Body   []byte
	// AllowHTTP lets the transport use plain http for this request. Without it
	// the transport refuses anything but https.
	AllowHTTP bool
}

// Response is the part of the answer a channel needs. The body is not read:
// what a service answers is no business of the guard and could echo a secret.
type Response struct {
	Status     int
	RetryAfter time.Duration
}

// Transport sends a request. An error that matches [ErrNotSent] means no byte
// of the request left the machine, so sending again cannot duplicate it. Any
// other error is ambiguous: the request may have arrived. An error must never
// carry the URL, the headers or the body.
type Transport interface {
	Do(ctx context.Context, r Request) (Response, error)
}

// ErrNotSent marks a failure before the request was written, such as a refused
// connection.
var ErrNotSent = errors.New("notify: request not sent")

// ErrorKind says what went wrong with a send, so that no caller reads error text.
type ErrorKind string

// The kinds of failure.
const (
	// ErrTransient may work later: a server error, a refused connection.
	ErrTransient ErrorKind = "transient"
	// ErrRateLimited means the service asked to slow down.
	ErrRateLimited ErrorKind = "rate_limited"
	// ErrForbidden means the credential or the permission is wrong.
	ErrForbidden ErrorKind = "forbidden"
	// ErrNotFound means the address, topic or chat does not exist.
	ErrNotFound ErrorKind = "not_found"
	// ErrBadRequest means the service refused the message itself.
	ErrBadRequest ErrorKind = "bad_request"
	// ErrAmbiguous means the request was written but no answer came, so the
	// message may have been delivered. It is not sent again.
	ErrAmbiguous ErrorKind = "ambiguous"
	// ErrCredential means a credential could not be read.
	ErrCredential ErrorKind = "credential"
)

// Permanent reports whether the failure will repeat until a person fixes the
// channel. Such a channel is paused until `zaslon notify test` succeeds.
func (k ErrorKind) Permanent() bool {
	return k == ErrForbidden || k == ErrNotFound || k == ErrCredential
}

// Result is the outcome of one send.
type Result struct {
	OK         bool
	Kind       ErrorKind
	RetryAfter time.Duration
}

// Sent is the successful result.
func Sent() Result { return Result{OK: true} }

// Failed is a failed result of the given kind.
func Failed(k ErrorKind) Result { return Result{Kind: k} }

// Delivered reports whether the event counts as handled for this channel: it
// arrived, or it may have, and a second send would risk a duplicate.
func (r Result) Delivered() bool { return r.OK || r.Kind == ErrAmbiguous }

// Channel delivers a message to one place.
type Channel interface {
	Send(ctx context.Context, m Message) Result
}

// Runner starts a local program, for the command channel and for reading the
// keychain. stdin may be nil.
type Runner interface {
	Run(ctx context.Context, name string, args []string, stdin []byte) ([]byte, error)
}

// Deps is what channels need from the outside world.
type Deps struct {
	Cfg       Config
	Transport Transport
	Runner    Runner
	Secrets   Secrets
}

// Build makes the channel of a spec. It reads the credentials the channel needs,
// so a flush with nothing to send never touches the keychain. The error never
// contains a secret, and a failure to read one is an [ErrCredential] result at
// send time rather than here, so one broken channel cannot stop another.
func Build(spec ChannelSpec, d Deps) (Channel, error) {
	if spec.Type != TypeCommand && d.Transport == nil {
		return nil, ErrNoTransport
	}
	switch spec.Type {
	case TypeWebhook:
		return newWebhook(spec, d), nil
	case TypeSlack:
		return newSlack(spec, d), nil
	case TypeNtfy:
		return newNtfy(spec, d), nil
	case TypeTelegram:
		return newTelegram(spec, d), nil
	case TypeCommand:
		return newCommand(spec, d), nil
	}
	return nil, fmt.Errorf("notify: unknown channel type %q", spec.Type)
}

// classify maps an HTTP status to a result.
func classify(r Response) Result {
	switch r.Status {
	case http429:
		return Result{Kind: ErrRateLimited, RetryAfter: r.RetryAfter}
	case 401, 403:
		return Failed(ErrForbidden)
	case 404, 410:
		return Failed(ErrNotFound)
	}
	switch r.Status / statusClass {
	case 2:
		return Sent()
	case 3, 4:
		return Failed(ErrBadRequest)
	}
	return Failed(ErrTransient)
}

// Status numbers the channels tell apart.
const (
	http429     = 429
	statusClass = 100
)

// sendRequest runs a request through the transport and classifies the outcome.
func sendRequest(ctx context.Context, t Transport, req Request) Result {
	resp, err := t.Do(ctx, req)
	switch {
	case err == nil:
		return classify(resp)
	case errors.Is(err, ErrNotSent):
		return Failed(ErrTransient)
	}
	return Failed(ErrAmbiguous)
}

// ErrNoTransport means a channel needs the network and the build gave it none.
var ErrNoTransport = errors.New("notify: no transport")
