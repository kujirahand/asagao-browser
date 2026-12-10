package mcpcmd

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
	"sync"

	"github.com/kujirahand/asagao-browser/internal/driver"
)

// JSON-RPC 2.0 error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

// supportedProtocolVersions lists the MCP protocol versions this server
// speaks, newest first. All features used here (initialize, ping,
// tools/list, tools/call with text/image content and isError) are
// identical across these revisions.
var supportedProtocolVersions = []string{
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
}

type rpcRequest struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method"`
	Params  json.RawMessage  `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func newRPCError(code int, format string, args ...any) *rpcError {
	return &rpcError{Code: code, Message: fmt.Sprintf(format, args...)}
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type mcpContent struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"`
	MimeType string `json:"mimeType,omitempty"`
}

type mcpToolResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError,omitempty"`
}

func textResult(text string) mcpToolResult {
	return mcpToolResult{Content: []mcpContent{{Type: "text", Text: text}}}
}

func imageResult(base64Data, mimeType string) mcpToolResult {
	return mcpToolResult{Content: []mcpContent{{Type: "image", Data: base64Data, MimeType: mimeType}}}
}

func errorResult(format string, args ...any) mcpToolResult {
	return mcpToolResult{
		Content: []mcpContent{{Type: "text", Text: fmt.Sprintf(format, args...)}},
		IsError: true,
	}
}

type server struct {
	drv       *driver.Driver
	version   string
	allowFile bool
	writeMu   sync.Mutex
}

func newServer(drv *driver.Driver, version string, allowFile bool) *server {
	if version == "" {
		version = "dev"
	}
	return &server{
		drv:       drv,
		version:   version,
		allowFile: allowFile,
	}
}

type readEvent struct {
	line []byte
	err  error
}

// serve reads newline-delimited JSON-RPC 2.0 messages from r and writes
// responses to w until r reaches EOF or ctx is canceled.
func (s *server) serve(ctx context.Context, r io.Reader, w io.Writer) error {
	ch := make(chan readEvent)
	go func() {
		defer close(ch)
		br := bufio.NewReader(r)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				ch <- readEvent{line: line}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					ch <- readEvent{err: err}
				}
				return
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-ch:
			if !ok {
				return nil
			}
			if ev.err != nil {
				return ev.err
			}
			line := bytes.TrimSpace(ev.line)
			if len(line) == 0 {
				continue
			}
			resp := s.handleLine(line)
			if resp == nil {
				continue
			}
			if err := s.writeResponse(w, resp); err != nil {
				return err
			}
		}
	}
}

func (s *server) writeResponse(w io.Writer, resp *rpcResponse) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(resp); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, err := w.Write(buf.Bytes())
	return err
}

func (s *server) handleLine(line []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   newRPCError(codeParseError, "parse error: %v", err),
		}
	}
	// Notifications carry no id and must never receive a response.
	isNotification := req.ID == nil
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		if isNotification {
			return nil
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      *req.ID,
			Error:   newRPCError(codeInvalidRequest, "invalid JSON-RPC 2.0 request"),
		}
	}

	result, rerr := s.dispatch(req.Method, req.Params)
	if isNotification {
		return nil
	}
	if rerr != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      *req.ID,
			Error:   rerr,
		}
	}
	if result == nil {
		result = map[string]any{}
	}
	return &rpcResponse{
		JSONRPC: "2.0",
		ID:      *req.ID,
		Result:  result,
	}
}

func (s *server) dispatch(method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return s.handleInitialize(params)
	case "notifications/initialized", "notifications/cancelled":
		return nil, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.tools()}, nil
	case "tools/call":
		return s.handleToolCall(params)
	default:
		if strings.HasPrefix(method, "notifications/") {
			return nil, nil
		}
		return nil, newRPCError(codeMethodNotFound, "method not found: %s", method)
	}
}

func (s *server) handleInitialize(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	version := supportedProtocolVersions[0]
	if slices.Contains(supportedProtocolVersions, p.ProtocolVersion) {
		version = p.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities": map[string]any{
			"tools": map[string]any{},
		},
		"serverInfo": map[string]any{
			"name":    "asagao",
			"version": s.version,
		},
	}, nil
}

func decodeParams(raw json.RawMessage, dst any) *rpcError {
	if len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return newRPCError(codeInvalidParams, "invalid params: %v", err)
	}
	return nil
}
