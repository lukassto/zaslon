package mcpanalyst

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Server answers MCP requests from one client.
type Server struct {
	cfg     Config
	src     Source
	version string
}

// New builds a server. version is the version of the guard.
func New(cfg Config, src Source, version string) *Server {
	return &Server{cfg: cfg, src: src, version: version}
}

// Serve reads newline-delimited JSON-RPC messages from r and writes the
// answers to w until r ends or ctx is done. Requests are answered one at a time.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	br := bufio.NewReaderSize(r, 64*1024)
	enc := json.NewEncoder(w)
	for ctx.Err() == nil {
		line, tooLong, err := readLine(br, s.cfg.Limits.MaxMessageBytes)
		if len(bytes.TrimSpace(line)) > 0 || tooLong {
			if resp := s.handleLine(ctx, line, tooLong); resp != nil {
				if werr := enc.Encode(resp); werr != nil {
					return fmt.Errorf("mcpanalyst: write: %w", werr)
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("mcpanalyst: read: %w", err)
		}
	}
	return nil
}

// readLine reads up to max bytes of a line. A longer line is read to its end
// and dropped, and tooLong is set, so one huge message cannot exhaust memory.
func readLine(br *bufio.Reader, limit int) (line []byte, tooLong bool, err error) {
	for {
		chunk, rerr := br.ReadSlice('\n')
		if !tooLong {
			if len(line)+len(chunk) > limit {
				tooLong, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		if errors.Is(rerr, bufio.ErrBufferFull) {
			continue
		}
		if rerr != nil {
			return line, tooLong, fmt.Errorf("read line: %w", rerr)
		}
		return line, tooLong, nil
	}
}

func (s *Server) handleLine(ctx context.Context, line []byte, tooLong bool) *Response {
	if tooLong {
		return fail(nullID(), codeInvalidRequest, "the message is too long")
	}
	req, id, perr := ParseRequest(line)
	if perr != nil {
		return fail(id, perr.Code, perr.Message)
	}
	return s.Handle(ctx, req)
}

func fail(id json.RawMessage, code int, msg string) *Response {
	return &Response{JSONRPC: "2.0", ID: id, Error: &RPCError{Code: code, Message: msg}}
}

// Handle answers one request, or returns nil for a notification.
func (s *Server) Handle(ctx context.Context, req Request) *Response {
	if req.IsNotification() {
		// A notification never gets an answer, whatever it asks for. The only
		// one that matters is notifications/initialized, which needs no action.
		return nil
	}
	ok := func(v any) *Response { return &Response{JSONRPC: "2.0", ID: req.ID, Result: v} }
	switch req.Method {
	case "initialize":
		return ok(s.initialize(req.Params))
	case "ping":
		return ok(struct{}{})
	case "tools/list":
		return ok(map[string]any{"tools": s.tools(ctx)})
	case "tools/call":
		res, rerr := s.call(ctx, req.Params)
		if rerr != nil {
			return fail(req.ID, rerr.Code, rerr.Message)
		}
		return ok(res)
	}
	return fail(req.ID, codeNoMethod, "unknown method")
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	v := s.cfg.ProtocolVersions[0]
	if slices.Contains(s.cfg.ProtocolVersions, p.ProtocolVersion) {
		v = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": v,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": s.cfg.ServerName, "version": s.version},
		"instructions":    s.cfg.Instructions,
	}
}

func (s *Server) tools(ctx context.Context) []map[string]any {
	sch := schemas()
	out := make([]map[string]any, 0, len(toolNames()))
	for _, n := range toolNames() {
		desc := s.cfg.Tools[n].Description
		if n == toolQuery {
			desc += s.viewsText(ctx)
		}
		out = append(out, map[string]any{"name": n, "description": desc, "inputSchema": sch[n]})
	}
	return out
}

// viewsText lists the views and their columns, so a model can write a
// statement without a first round trip. A failure leaves it out.
func (s *Server) viewsText(ctx context.Context) string {
	v, err := s.src.QueryViews(ctx)
	if err != nil || len(v.Views) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, " Views (at most %d rows, %d ms per statement):", v.MaxRows, v.TimeoutMs)
	for _, view := range v.Views {
		cols := make([]string, 0, len(view.Columns))
		for _, c := range view.Columns {
			cols = append(cols, c.Name)
		}
		fmt.Fprintf(&b, " %s(%s);", view.Name, strings.Join(cols, ", "))
	}
	return b.String()
}

func (s *Server) call(ctx context.Context, params json.RawMessage) (map[string]any, *RPCError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &RPCError{codeInvalidParams, "tools/call needs a name"}
	}
	run := s.handler(p.Name)
	if run == nil {
		return nil, &RPCError{codeInvalidParams, "unknown tool"}
	}
	res, err := run(ctx, p.Arguments)
	var te toolError
	switch {
	case errors.As(err, &te):
		return textResult(te.msg, nil, true), nil
	case err != nil:
		return nil, &RPCError{codeInternal, "the tool failed"}
	}
	text, merr := json.Marshal(res)
	if merr != nil {
		return nil, &RPCError{codeInternal, "the result could not be encoded"}
	}
	if len(text) > s.cfg.Limits.MaxResultBytes {
		return textResult(fmt.Sprintf("the result is larger than %d bytes, ask for fewer rows or columns", s.cfg.Limits.MaxResultBytes), nil, true), nil
	}
	return textResult(string(text), json.RawMessage(text), false), nil
}

// handler returns the function of a tool, nil for an unknown name.
func (s *Server) handler(name string) func(context.Context, json.RawMessage) (any, error) {
	switch name {
	case toolQuery:
		return s.callQuery
	case toolExplain:
		return s.callExplain
	case toolDraftRule:
		return s.callDraft
	}
	return nil
}

func textResult(text string, structured json.RawMessage, isErr bool) map[string]any {
	m := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
	if structured != nil {
		m["structuredContent"] = structured
	}
	return m
}
