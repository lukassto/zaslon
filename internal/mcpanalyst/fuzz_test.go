package mcpanalyst

import (
	"context"
	"io"
	"strings"
	"testing"
)

// FuzzParseRequest feeds arbitrary bytes to the request parser and to the full
// handler. Whatever arrives, there is no panic, an error carries a usable id,
// and a request gets an answer with the same id.
func FuzzParseRequest(f *testing.F) {
	for _, s := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":"a","method":"tools/call","params":{"name":"query","arguments":{"sql":"SELECT 1"}}}`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1e999,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":{"a":[1]},"method":7}`,
		``, `null`, `"x"`, `{`,
	} {
		f.Add([]byte(s))
	}
	cfg, err := DefaultConfig()
	if err != nil {
		f.Fatal(err)
	}
	s := New(cfg, &fakeSource{valid: true}, "v")
	f.Fuzz(func(t *testing.T, line []byte) {
		req, id, perr := ParseRequest(line)
		if perr != nil {
			if len(id) == 0 {
				t.Fatalf("error without an id to answer: %v", perr)
			}
			return
		}
		if req.Method == "" {
			t.Fatal("a request without a method was accepted")
		}
		resp := s.Handle(context.Background(), req)
		if req.IsNotification() != (resp == nil) {
			t.Fatalf("notification = %v but answer = %v", req.IsNotification(), resp)
		}
		if resp != nil && string(resp.ID) != string(req.ID) {
			t.Fatalf("answer id %s for request id %s", resp.ID, req.ID)
		}
		// The whole loop must also survive the bytes.
		_ = s.Serve(context.Background(), strings.NewReader(string(line)+"\n"), io.Discard)
	})
}
