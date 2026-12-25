// Command pidesigner-mcp is a stdio MCP server that exposes the design
// workspace to any coding editor.
//
// The server holds no state and never touches the filesystem: every tool
// resolves to an HTTP call against the running daemon. That keeps the server
// safe to spawn from an editor and lets the daemon remain the single owner of
// project state.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	protocolVersion  = "2025-06-18"
	fallbackProtocol = "2024-11-05"
	defaultDaemonURL = "http://127.0.0.1:7457"
	serverName       = "pidesigner"
	serverVersion    = "0.1.0"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type server struct {
	daemon    string
	discovery string
	http      *http.Client

	outMu sync.Mutex // serializes responses from concurrent tool calls
	out   *bufio.Writer

	mu    sync.Mutex
	calls map[string]context.CancelFunc // in-flight tool calls by request id
}

func main() {
	var (
		daemon    = flag.String("daemon", envOr("PIDESIGNER_DAEMON", defaultDaemonURL), "daemon base URL")
		discovery = flag.String("discovery", "", "runtime discovery file written by the native app")
		print     = flag.Bool("print-config", false, "print an MCP client config snippet and exit")
		client    = flag.String("client", "generic", "client to print a config for (generic|claude|cursor|codex|pi)")
	)
	flag.Parse()

	if *print {
		fmt.Print(configSnippet(*client, *daemon))
		return
	}

	s := &server{
		daemon:    strings.TrimRight(*daemon, "/"),
		discovery: *discovery,
		http:      &http.Client{Timeout: 120 * time.Second},
		out:       bufio.NewWriter(os.Stdout),
	}
	if err := s.serve(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "pidesigner-mcp:", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// serve reads newline-delimited JSON-RPC messages from stdin. Tool calls run
// off the read loop so a slow render cannot block pings, other calls, or
// its own cancellation; calls still in flight at EOF finish before it returns.
func (s *server) serve(ctx context.Context) error {
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	var inflight sync.WaitGroup
	defer inflight.Wait()
	for {
		line, err := readLine(in)
		if len(line) > 0 {
			if isToolCall(line) {
				inflight.Go(func() { s.handle(ctx, line) })
			} else {
				s.handle(ctx, line)
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func isToolCall(line []byte) bool {
	var req struct {
		Method string `json:"method"`
	}
	return json.Unmarshal(line, &req) == nil && req.Method == "tools/call"
}

// cancelCall stops the in-flight tool call a notifications/cancelled names.
func (s *server) cancelCall(req rpcRequest) {
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(req.Params, &p) != nil {
		return
	}
	s.mu.Lock()
	cancel := s.calls[string(p.RequestID)]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// readLine reads one LF-terminated record without treating U+2028/U+2029 as
// boundaries.
func readLine(r *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return buf, err
		}
		break
	}
	return bytes.TrimRight(buf, "\r\n"), nil
}

func (s *server) handle(ctx context.Context, line []byte) {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		s.write(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error: " + err.Error()}})
		return
	}
	// Notifications carry no id and expect no response.
	isNotification := len(req.ID) == 0

	switch req.Method {
	case "initialize":
		s.respond(req, map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{"subscribe": false, "listChanged": false},
				"prompts":   map[string]any{"listChanged": false},
			},
			"serverInfo":   map[string]any{"name": serverName, "version": serverVersion},
			"instructions": serverInstructions,
		})
	case "notifications/cancelled":
		s.cancelCall(req)
	case "notifications/initialized":
		// No response for notifications.
	case "ping":
		s.respond(req, map[string]any{})
	case "tools/list":
		s.respond(req, map[string]any{"tools": toolDefinitions()})
	case "tools/call":
		s.callTool(ctx, req)
	case "resources/list":
		s.respond(req, map[string]any{"resources": s.resources(ctx)})
	case "resources/read":
		s.readResource(ctx, req)
	case "prompts/list":
		s.respond(req, map[string]any{"prompts": promptDefinitions()})
	case "prompts/get":
		s.getPrompt(req)
	default:
		if !isNotification {
			s.write(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}})
		}
	}
}

func (s *server) respond(req rpcRequest, result any) {
	if len(req.ID) == 0 {
		return
	}
	s.write(rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

func (s *server) write(resp any) {
	b, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.outMu.Lock()
	defer s.outMu.Unlock()
	_, _ = s.out.Write(b)
	_ = s.out.WriteByte('\n')
	_ = s.out.Flush()
}

func toolError(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": msg}},
		"isError": true,
	}
}

func argStr(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func integerArg(value any) (int, bool) {
	n, ok := value.(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
		return 0, false
	}
	intLimit := math.Ldexp(1, strconv.IntSize-1)
	if n < -intLimit || n >= intLimit {
		return 0, false
	}
	return int(n), true
}

// ---------------------------------------------------------- resource layer

func (s *server) resources(ctx context.Context) []map[string]any {
	var out []map[string]any
	resp, err := s.http.Get(s.baseURL() + "/api/design-systems")
	if err == nil {
		defer resp.Body.Close()
		var payload struct {
			DesignSystems []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"designSystems"`
		}
		if json.NewDecoder(resp.Body).Decode(&payload) == nil {
			for _, ds := range payload.DesignSystems {
				out = append(out, map[string]any{
					"uri":         "od://design-systems/" + ds.ID + "/DESIGN.md",
					"name":        ds.ID + " design system",
					"description": "Brand contract: palette, typography, voice.",
					"mimeType":    "text/markdown",
				})
			}
		}
	}
	resp2, err := s.http.Get(s.baseURL() + "/api/skills")
	if err == nil {
		defer resp2.Body.Close()
		var payload struct {
			Skills []struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"skills"`
		}
		if json.NewDecoder(resp2.Body).Decode(&payload) == nil {
			for _, sk := range payload.Skills {
				out = append(out, map[string]any{
					"uri":         "od://skills/" + sk.ID + "/SKILL.md",
					"name":        sk.ID + " skill",
					"description": sk.Description,
					"mimeType":    "text/markdown",
				})
			}
		}
	}
	return out
}

func (s *server) readResource(ctx context.Context, req rpcRequest) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.URI) == "" {
		s.respondError(req, -32602, "invalid params: uri is required")
		return
	}

	var (
		endpoint       string
		isDesignSystem bool
	)
	switch {
	case strings.HasPrefix(p.URI, "od://design-systems/") && strings.HasSuffix(p.URI, "/DESIGN.md"):
		id := strings.TrimSuffix(strings.TrimPrefix(p.URI, "od://design-systems/"), "/DESIGN.md")
		if id == "" || strings.Contains(id, "/") {
			s.respondError(req, -32002, "resource not found: "+p.URI)
			return
		}
		endpoint = "/api/design-systems/" + url.PathEscape(id) + "/context"
		isDesignSystem = true
	case strings.HasPrefix(p.URI, "od://skills/") && strings.HasSuffix(p.URI, "/SKILL.md"):
		id := strings.TrimSuffix(strings.TrimPrefix(p.URI, "od://skills/"), "/SKILL.md")
		if id == "" || strings.Contains(id, "/") {
			s.respondError(req, -32002, "resource not found: "+p.URI)
			return
		}
		endpoint = "/api/skills/" + url.PathEscape(id) + "/document"
	default:
		s.respondError(req, -32002, "resource not found: "+p.URI)
		return
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, s.baseURL()+endpoint, nil)
	if err != nil {
		s.respondError(req, -32603, "resource retrieval failed: "+err.Error())
		return
	}
	resp, err := s.http.Do(httpReq)
	if err != nil {
		s.respondError(req, -32603, "resource retrieval failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		s.respondError(req, -32002, "resource not found: "+p.URI)
		return
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(resp.Body)
		s.respondError(req, -32603, fmt.Sprintf("resource retrieval failed: daemon returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
		return
	}

	var text string
	if isDesignSystem {
		var payload struct {
			DesignMD string `json:"designMd"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			s.respondError(req, -32603, "resource retrieval failed: invalid design-system response: "+err.Error())
			return
		}
		text = payload.DesignMD
	} else {
		var payload struct {
			Content string `json:"content"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			s.respondError(req, -32603, "resource retrieval failed: invalid skill response: "+err.Error())
			return
		}
		text = payload.Content
	}
	s.respond(req, map[string]any{
		"contents": []map[string]any{{"uri": p.URI, "mimeType": "text/markdown", "text": text}},
	})
}

func (s *server) respondError(req rpcRequest, code int, message string) {
	if len(req.ID) == 0 {
		return
	}
	s.write(rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: message}})
}

// ------------------------------------------------------------- client setup

func configSnippet(client, daemon string) string {
	cmd := "pidesigner-mcp"
	entry := map[string]any{
		"command": cmd,
		"args":    []string{"--daemon", daemon},
	}
	switch client {
	case "claude":
		return "Add to ~/.claude.json or .mcp.json:\n\n" + prettyJSON(map[string]any{
			"mcpServers": map[string]any{"pidesigner": entry},
		})
	case "cursor":
		return "Add to ~/.cursor/mcp.json:\n\n" + prettyJSON(map[string]any{
			"mcpServers": map[string]any{"pidesigner": entry},
		})
	case "codex":
		return "Add to ~/.codex/config.toml:\n\n[mcp_servers.pidesigner]\ncommand = \"" + cmd + "\"\nargs = [\"--daemon\", \"" + daemon + "\"]\n"
	case "pi":
		return "Add to ~/.pi/agent/mcp.json:\n\n" + prettyJSON(map[string]any{
			"mcpServers": map[string]any{"pidesigner": entry},
		})
	default:
		return prettyJSON(map[string]any{
			"mcpServers": map[string]any{"pidesigner": entry},
		})
	}
}

func prettyJSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b) + "\n"
}
