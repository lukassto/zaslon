package mcpanalyst

import (
	"bytes"
	"encoding/json"
	"errors"
)

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
)

// Request is one JSON-RPC request or notification.
type Request struct {
	Method string
	// ID is the raw id, empty for a notification.
	ID     json.RawMessage
	Params json.RawMessage
}

// IsNotification says whether the message wants no answer.
func (r Request) IsNotification() bool { return len(r.ID) == 0 }

// RPCError is the error object of a JSON-RPC answer.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return e.Message }

// nullID is the id of an answer to a message whose id could not be read.
func nullID() json.RawMessage { return json.RawMessage("null") }

// ParseRequest reads one message. Anything that is not a single JSON-RPC 2.0
// request object is an error that carries the id to answer with, which is null
// when the id could not be read. A batch is refused: the protocol versions the
// server speaks have no batches.
func ParseRequest(line []byte) (Request, json.RawMessage, *RPCError) {
	line = bytes.TrimSpace(line)
	if len(line) > 0 && line[0] == '[' {
		return Request{}, nullID(), &RPCError{codeInvalidRequest, "batches are not supported"}
	}
	var raw struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  *string         `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &raw); err != nil {
		return Request{}, nullID(), &RPCError{codeParse, "the message is not valid JSON"}
	}
	id, err := cleanID(raw.ID)
	if err != nil {
		return Request{}, nullID(), &RPCError{codeInvalidRequest, err.Error()}
	}
	switch {
	case raw.JSONRPC != "2.0":
		return Request{}, idOrNull(id), &RPCError{codeInvalidRequest, `jsonrpc must be "2.0"`}
	case raw.Method == nil || *raw.Method == "":
		return Request{}, idOrNull(id), &RPCError{codeInvalidRequest, "the message has no method"}
	}
	return Request{Method: *raw.Method, ID: id, Params: raw.Params}, nil, nil
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return nullID()
	}
	return id
}

// cleanID accepts a string or an integer id and treats a missing one as a
// notification. A null, fractional or structured id is invalid.
func cleanID(raw json.RawMessage) (json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	switch raw[0] {
	case '"':
		return raw, nil
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		var n json.Number
		if err := json.Unmarshal(raw, &n); err != nil {
			return nil, errors.New("the id is not valid")
		}
		if _, err := n.Int64(); err != nil {
			return nil, errors.New("the id must be a string or an integer")
		}
		return raw, nil
	}
	return nil, errors.New("the id must be a string or an integer")
}

// Response is one JSON-RPC answer.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}
