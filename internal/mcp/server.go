// Package mcp serves tools over the Model Context Protocol's stdio transport.
//
// It speaks the stateless revision 2026-07-28 and, for older clients, the
// revisions that open with an initialize handshake.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

const statelessVersion = "2026-07-28"

// handshakeVersions are the supported revisions that start with initialize,
// newest first.
var handshakeVersions = []string{"2025-11-25", "2025-06-18"}

const (
	methodInitialize = "initialize"
	methodPing       = "ping"
	methodDiscover   = "server/discover"
	methodListTools  = "tools/list"
	methodCallTool   = "tools/call"
)

// Server answers MCP requests with a fixed set of tools.
type Server struct {
	info         Info
	instructions string
	tools        []Tool
	// hasHandshake is set once a client sent initialize. From then on requests
	// without a protocol version are served under the handshake revisions.
	hasHandshake bool
}

// NewServer creates a server offering tools in the given order. The
// instructions tell the client's model when to use them.
func NewServer(info Info, instructions string, tools ...Tool) *Server {
	return &Server{info: info, instructions: instructions, tools: tools}
}

// Serve answers the newline-delimited requests from input, one at a time,
// until input ends.
func (s *Server) Serve(input io.Reader, output io.Writer) error {
	reader := bufio.NewReader(input)
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)

	for {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("read request: %w", readErr)
		}

		if answer := s.handleLine(bytes.TrimSpace(line)); answer != nil {
			if err := encoder.Encode(answer); err != nil {
				return fmt.Errorf("write response: %w", err)
			}
		}

		if readErr != nil {
			return nil
		}
	}
}

// handleLine returns the response to one line of input, or nil when it needs
// none.
func (s *Server) handleLine(line []byte) *response {
	if len(line) == 0 {
		return nil
	}

	message, failure := parseRequest(line)
	if failure != nil {
		return &response{JSONRPC: jsonRPCVersion, ID: message.ID, Error: failure}
	}

	if message.isNotification() {
		return nil
	}

	result, failure := s.handle(message)
	if failure != nil {
		return &response{JSONRPC: jsonRPCVersion, ID: message.ID, Error: failure}
	}

	return &response{JSONRPC: jsonRPCVersion, ID: message.ID, Result: result}
}

func (s *Server) handle(message request) (any, *rpcError) {
	if message.Method == methodInitialize {
		return s.initialize(message.Params)
	}

	isStateless, failure := s.checkProtocol(message.Params)
	if failure != nil {
		return nil, failure
	}

	switch {
	case message.Method == methodListTools:
		return s.listTools(isStateless), nil
	case message.Method == methodCallTool:
		return s.callTool(message.Params, isStateless)
	case message.Method == methodDiscover && isStateless:
		return s.discover(), nil
	case message.Method == methodPing && !isStateless:
		return struct{}{}, nil
	default:
		return nil, newError(codeMethodNotFound, "Method not found: %s", message.Method)
	}
}

type requestMeta struct {
	Meta struct {
		ProtocolVersion    string          `json:"io.modelcontextprotocol/protocolVersion"`
		ClientCapabilities json.RawMessage `json:"io.modelcontextprotocol/clientCapabilities"`
	} `json:"_meta"`
}

// checkProtocol reports whether the request uses the stateless revision, which
// declares its version in _meta, and rejects versions it cannot serve.
func (s *Server) checkProtocol(params json.RawMessage) (isStateless bool, failure *rpcError) {
	var meta requestMeta
	if failure := decodeParams(params, &meta); failure != nil {
		return false, failure
	}

	version := meta.Meta.ProtocolVersion

	switch {
	case version == "" && s.hasHandshake:
		return false, nil
	case version == "":
		return false, newError(codeInvalidParams, "Invalid params: _meta declares no protocol version, and initialize was not called")
	case version != statelessVersion:
		return false, unsupportedVersion(version)
	case len(meta.Meta.ClientCapabilities) == 0:
		return false, newError(codeInvalidParams, "Invalid params: _meta declares no client capabilities")
	default:
		return true, nil
	}
}

type unsupportedVersionData struct {
	Supported []string `json:"supported"`
	Requested string   `json:"requested"`
}

func unsupportedVersion(requested string) *rpcError {
	failure := newError(codeUnsupportedProtocolVersion, "Unsupported protocol version")
	failure.Data = unsupportedVersionData{Supported: []string{statelessVersion}, Requested: requested}

	return failure
}

// initialize opens a handshake session. It answers with the requested version
// when supported and offers the newest handshake version otherwise.
func (s *Server) initialize(params json.RawMessage) (any, *rpcError) {
	var requested struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if failure := decodeParams(params, &requested); failure != nil {
		return nil, failure
	}

	version := handshakeVersions[0]
	if slices.Contains(handshakeVersions, requested.ProtocolVersion) {
		version = requested.ProtocolVersion
	}

	s.hasHandshake = true

	return initializeResult{
		ProtocolVersion: version,
		ServerInfo:      s.info,
		Instructions:    s.instructions,
	}, nil
}

func (s *Server) discover() discoverResult {
	return discoverResult{
		envelope:          s.envelope(true),
		cacheHint:         newCacheHint(true),
		SupportedVersions: []string{statelessVersion},
		Instructions:      s.instructions,
	}
}

func (s *Server) listTools(isStateless bool) listToolsResult {
	descriptions := make([]toolDescription, 0, len(s.tools))
	for _, tool := range s.tools {
		descriptions = append(descriptions, describeTool(tool))
	}

	return listToolsResult{
		envelope:  s.envelope(isStateless),
		cacheHint: newCacheHint(isStateless),
		Tools:     descriptions,
	}
}

func (s *Server) callTool(params json.RawMessage, isStateless bool) (any, *rpcError) {
	var call struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if failure := decodeParams(params, &call); failure != nil {
		return nil, failure
	}

	index := slices.IndexFunc(s.tools, func(tool Tool) bool {
		return tool.Name == call.Name
	})
	if index < 0 {
		return nil, newError(codeInvalidParams, "Unknown tool: %s", call.Name)
	}

	blocks, err := s.tools[index].Call(call.Arguments)
	if err != nil {
		return callToolResult{
			envelope: s.envelope(isStateless),
			Content:  newTextContent(err.Error()),
			IsError:  true,
		}, nil
	}

	return callToolResult{envelope: s.envelope(isStateless), Content: newTextContent(blocks...)}, nil
}

func (s *Server) envelope(isStateless bool) envelope {
	if !isStateless {
		return envelope{}
	}

	return envelope{
		ResultType: resultTypeComplete,
		Meta:       map[string]any{metaServerInfo: s.info},
	}
}

func newCacheHint(isStateless bool) cacheHint {
	if !isStateless {
		return cacheHint{}
	}

	return cacheHint{TTLMillis: cacheTTLMillis, CacheScope: cacheScopePublic}
}
