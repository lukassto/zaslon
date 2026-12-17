package notifysend

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lukassto/zaslon/internal/notify"
)

// roundTrip answers from a function and records the requests. No socket opens.
type roundTrip struct {
	reqs   []*http.Request
	bodies []string
	answer func(*http.Request) (*http.Response, error)
}

func (r *roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	r.reqs = append(r.reqs, req)
	b, _ := io.ReadAll(req.Body)
	r.bodies = append(r.bodies, string(b))
	if r.answer == nil {
		return reply(200, nil), nil
	}
	return r.answer(req)
}

func reply(status int, h map[string]string) *http.Response {
	resp := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("a body that is never read"))}
	for k, v := range h {
		resp.Header.Set(k, v)
	}
	return resp
}

func newTransport(t *testing.T, rt http.RoundTripper) Transport {
	t.Helper()
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, NewClient(rt))
}

func TestDoSendsTheRequestAsGiven(t *testing.T) {
	rt := &roundTrip{answer: func(*http.Request) (*http.Response, error) {
		return reply(429, map[string]string{"Retry-After": "12"}), nil
	}}
	resp, err := newTransport(t, rt).Do(context.Background(), notify.Request{
		Method: "POST", URL: "https://hook.example.test/in", Header: map[string]string{"Content-Type": "application/json", "Authorization": "Bearer x"}, Body: []byte(`{"a":1}`),
	})
	if err != nil || resp.Status != 429 || resp.RetryAfter != 12*time.Second {
		t.Fatalf("resp %+v, %v", resp, err)
	}
	req := rt.reqs[0]
	if req.Method != http.MethodPost || req.Header.Get("Authorization") != "Bearer x" || req.Header.Get("User-Agent") != "zaslon-notify" || rt.bodies[0] != `{"a":1}` {
		t.Errorf("request %v %v %q", req.Method, req.Header, rt.bodies[0])
	}
}

func TestDoRefusesWhatIsNotHTTPS(t *testing.T) {
	tests := []struct {
		name string
		req  notify.Request
		ok   bool
	}{
		{"https", notify.Request{Method: "POST", URL: "https://h.example.test/x"}, true},
		{"http", notify.Request{Method: "POST", URL: "http://h.example.test/x"}, false},
		{"http allowed by the request", notify.Request{Method: "POST", URL: "http://h.example.test/x", AllowHTTP: true}, true},
		{"http on this machine", notify.Request{Method: "POST", URL: "http://localhost:8080/x"}, true},
		{"http on loopback address", notify.Request{Method: "POST", URL: "http://127.0.0.1/x"}, true},
		{"other scheme", notify.Request{Method: "POST", URL: "file:///etc/passwd", AllowHTTP: true}, false},
		{"user info", notify.Request{Method: "POST", URL: "https://u:p@h.example.test/x"}, false},
		{"no host", notify.Request{Method: "POST", URL: "https:///x"}, false},
		{"garbage", notify.Request{Method: "POST", URL: "ht tp://x"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rt := &roundTrip{}
			_, err := newTransport(t, rt).Do(context.Background(), tc.req)
			if (err == nil) != tc.ok || (err != nil && len(rt.reqs) != 0) {
				t.Errorf("err = %v, requests %d", err, len(rt.reqs))
			}
		})
	}
}

func TestDoNeverFollowsARedirect(t *testing.T) {
	rt := &roundTrip{answer: func(*http.Request) (*http.Response, error) {
		return reply(302, map[string]string{"Location": "https://elsewhere.example.test/steal"}), nil
	}}
	resp, err := newTransport(t, rt).Do(context.Background(), notify.Request{Method: "POST", URL: "https://hook.example.test/in", Body: []byte("x")})
	if err != nil || resp.Status != 302 || len(rt.reqs) != 1 {
		t.Errorf("resp %+v, %v, requests %d", resp, err, len(rt.reqs))
	}
}

func TestDoErrorsHoldNothingOfTheRequest(t *testing.T) {
	const secretURL = "https://api.example.test/bot123456:SECRET/sendMessage"
	t.Run("not connected", func(t *testing.T) {
		rt := &roundTrip{answer: func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused to " + secretURL)}
		}}
		_, err := newTransport(t, rt).Do(context.Background(), notify.Request{Method: "POST", URL: secretURL})
		if !errors.Is(err, notify.ErrNotSent) || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("failed after the write", func(t *testing.T) {
		rt := &roundTrip{answer: func(*http.Request) (*http.Response, error) {
			return nil, errors.New("read tcp: timeout talking to " + secretURL)
		}}
		_, err := newTransport(t, rt).Do(context.Background(), notify.Request{Method: "POST", URL: secretURL})
		if err == nil || errors.Is(err, notify.ErrNotSent) || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("refused address", func(t *testing.T) {
		_, err := newTransport(t, &roundTrip{}).Do(context.Background(), notify.Request{Method: "POST", URL: "http://x.example.test/SECRET"})
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestRetryAfter(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"": 0, "30": 30 * time.Second, " 5 ": 5 * time.Second, "-1": 0, "soon": 0,
		"Wed, 21 Oct 2026 07:28:00 GMT": 0, "99999999999999999999": 0, "4294967296": 0,
	} {
		if got := retryAfter(in); got != want {
			t.Errorf("retryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestClientRequiresTLS12(t *testing.T) {
	tr, ok := NewClient(nil).Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Errorf("transport %#v", NewClient(nil).Transport)
	}
	if tr.TLSClientConfig.InsecureSkipVerify {
		t.Error("certificates must be verified")
	}
}

func TestDefaultConfigLoads(t *testing.T) {
	if _, err := DefaultConfig(); err != nil {
		t.Fatal(err)
	}
}
