package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
)

const jsonRPCVersion = "2.0"

const (
	codeParseError                 = -32700
	codeInvalidRequest             = -32600
	codeMethodNotFound             = -32601
	codeInvalidParams              = -32602
	codeUnsupportedProtocolVersion = -32022
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func newError(code int, format string, args ...any) *rpcError {
	return &rpcError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// parseRequest decodes one line of input. The returned request carries the id
// whenever it could be read, so an error can be correlated.
func parseRequest(line []byte) (request, *rpcError) {
	if !json.Valid(line) {
		return request{}, newError(codeParseError, "Parse error: message is not valid JSON")
	}

	var message request
	if err := json.Unmarshal(line, &message); err != nil {
		return request{}, newError(codeInvalidRequest, "Invalid request: %v", err)
	}

	if !isValidID(message.ID) {
		return request{}, newError(codeInvalidRequest, "Invalid request: id must be a string or a number")
	}

	if message.JSONRPC != jsonRPCVersion || message.Method == "" {
		return message, newError(codeInvalidRequest, "Invalid request: not a JSON-RPC %s request", jsonRPCVersion)
	}

	return message, nil
}

// isNotification reports whether the sender expects no answer.
func (r request) isNotification() bool {
	return len(r.ID) == 0
}

// isValidID accepts strings, numbers and a missing id, which marks a
// notification.
func isValidID(id json.RawMessage) bool {
	if len(id) == 0 || id[0] == '"' || id[0] == '-' {
		return true
	}

	return id[0] >= '0' && id[0] <= '9'
}

// decodeParams decodes params into target. Missing params leave it untouched.
func decodeParams(params json.RawMessage, target any) *rpcError {
	if len(bytes.TrimSpace(params)) == 0 {
		return nil
	}

	if err := json.Unmarshal(params, target); err != nil {
		return newError(codeInvalidParams, "Invalid params: %v", err)
	}

	return nil
}
