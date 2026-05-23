// Package mcp implements the MCP stdio server for pitchd.
// Protocol: https://spec.modelcontextprotocol.io/
// Pattern adapted from Gentleman-Programming/engram (MIT).
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/pfgrillo/pitchd/internal/store"
)

// ─────────────────────────────────────────────
// JSON-RPC 2.0 types
// ─────────────────────────────────────────────

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MCP result envelope for tool calls.
type toolResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Tool definition returned in tools/list.
type toolDef struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema jsonSchema `json:"inputSchema"`
}

type jsonSchema struct {
	Type       string              `json:"type"`
	Properties map[string]schemaProp `json:"properties,omitempty"`
	Required   []string            `json:"required,omitempty"`
}

type schemaProp struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Enum        []string `json:"enum,omitempty"`
}

// ─────────────────────────────────────────────
// Server
// ─────────────────────────────────────────────

// Server is the MCP stdio server.
type Server struct {
	db      *store.DB
	tools   map[string]toolDef
	handler map[string]func(params json.RawMessage) (any, error)
	in      io.Reader
	out     io.Writer
}

// New creates a Server backed by the given store.
func New(db *store.DB) *Server {
	s := &Server{
		db:      db,
		tools:   make(map[string]toolDef),
		handler: make(map[string]func(json.RawMessage) (any, error)),
		in:      os.Stdin,
		out:     os.Stdout,
	}
	s.register()
	return s
}

// Run reads JSON-RPC messages from stdin and writes responses to stdout.
// This is the stdio transport expected by MCP clients.
func (s *Server) Run() error {
	scanner := bufio.NewScanner(s.in)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			s.writeError(nil, -32700, "parse error")
			continue
		}

		s.dispatch(req)
	}

	return scanner.Err()
}

func (s *Server) dispatch(req request) {
	switch req.Method {
	case "initialize":
		s.write(response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "pitchd", "version": "0.1.0"},
			},
		})

	case "tools/list":
		list := make([]toolDef, 0, len(s.tools))
		for _, t := range s.tools {
			list = append(list, t)
		}
		s.write(response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": list}})

	case "tools/call":
		s.handleToolCall(req)

	case "notifications/initialized":
		// no response needed

	default:
		s.writeError(req.ID, -32601, fmt.Sprintf("method not found: %s", req.Method))
	}
}

func (s *Server) handleToolCall(req request) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		s.writeError(req.ID, -32602, "invalid params")
		return
	}

	fn, ok := s.handler[p.Name]
	if !ok {
		s.writeError(req.ID, -32601, fmt.Sprintf("unknown tool: %s", p.Name))
		return
	}

	result, err := fn(p.Arguments)
	if err != nil {
		s.write(response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: toolResult{
				Content: []contentBlock{{Type: "text", Text: fmt.Sprintf("error: %s", err.Error())}},
				IsError: true,
			},
		})
		return
	}

	s.write(response{JSONRPC: "2.0", ID: req.ID, Result: result})
}

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

func (s *Server) write(r response) {
	b, _ := json.Marshal(r)
	fmt.Fprintf(s.out, "%s\n", b)
}

func (s *Server) writeError(id any, code int, msg string) {
	s.write(response{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	})
}

func ok(text string) toolResult {
	return toolResult{Content: []contentBlock{{Type: "text", Text: text}}}
}

func errResult(err error) toolResult {
	return toolResult{
		Content: []contentBlock{{Type: "text", Text: err.Error()}},
		IsError: true,
	}
}

// addTool registers a tool definition and its handler.
func (s *Server) addTool(def toolDef, fn func(json.RawMessage) (any, error)) {
	s.tools[def.Name] = def
	s.handler[def.Name] = fn
}
