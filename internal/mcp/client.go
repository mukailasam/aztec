// Package mcp provides Model Context Protocol client for external tool servers.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"sync"
	"time"
)

// MCP JSON-RPC types
const (
	JSONRPCVersion = "2.0"
	MethodPing     = "ping"
)

// Client implements the MCP protocol client
type Client struct {
	mu         sync.Mutex
	config     *ServerConfig
	httpClient *http.Client
	cmd        *exec.Cmd
	cmdStdin   io.WriteCloser
	cmdStdout  *bufio.Reader
	serverInfo *ServerInfo
	tools      []Tool
	connected  bool
	idCounter  int64
}

// ServerConfig configures an MCP server connection
type ServerConfig struct {
	Name    string            `json:"name"`
	Type    string            `json:"type"` // "stdio" or "http"
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     []string          `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Timeout int               `json:"timeout,omitempty"`
}

// ServerInfo contains server information
type ServerInfo struct {
	Name      string                 `json:"name"`
	Version   string                 `json:"version"`
	Capabilities ServerCapabilities `json:"capabilities"`
}

// ServerCapabilities describes server capabilities
type ServerCapabilities struct {
	Tools   *ToolCapabilities   `json:"tools,omitempty"`
	Resources *ResourceCapabilities `json:"resources,omitempty"`
	Prompts *PromptCapabilities `json:"prompts,omitempty"`
}

// ToolCapabilities describes tool capabilities
type ToolCapabilities struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// ResourceCapabilities describes resource capabilities
type ResourceCapabilities struct {
	Subscribe   bool `json:"subscribe,omitempty"`
	ListChanged bool `json:"listChanged,omitempty"`
}

// PromptCapabilities describes prompt capabilities
type PromptCapabilities struct {
	ListChanged bool `json:"listChanged,omitempty"`
}

// Tool represents an MCP tool
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Resource represents an MCP resource
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// Prompt represents an MCP prompt
type Prompt struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// PromptArgument defines a prompt argument
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// NewClient creates a new MCP client
func NewClient(config *ServerConfig) *Client {
	timeout := config.Timeout
	if timeout == 0 {
		timeout = 30
	}

	return &Client{
		config: config,
		httpClient: &http.Client{
			Timeout: time.Duration(timeout) * time.Second,
		},
		idCounter: 0,
	}
}

// Connect establishes connection to the MCP server
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return nil
	}

	switch c.config.Type {
	case "stdio":
		return c.connectStdio(ctx)
	case "http", "sse":
		return c.connectHTTP(ctx)
	default:
		return fmt.Errorf("unknown server type: %s", c.config.Type)
	}
}

// connectStdio connects to a stdio-based MCP server
func (c *Client) connectStdio(ctx context.Context) error {
	if c.config.Command == "" {
		return fmt.Errorf("command is required for stdio server")
	}

	cmd := exec.CommandContext(ctx, c.config.Command, c.config.Args...)
	if len(c.config.Env) > 0 {
		cmd.Env = append(cmd.Environ(), c.config.Env...)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	c.cmd = cmd
	c.cmdStdin = stdin
	c.cmdStdout = bufio.NewReader(stdout)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start server: %w", err)
	}

	// Initialize the server
	return c.initialize(ctx)
}

// connectHTTP connects to an HTTP/SSE-based MCP server
func (c *Client) connectHTTP(ctx context.Context) error {
	if c.config.URL == "" {
		return fmt.Errorf("URL is required for HTTP server")
	}

	// Initialize the server
	return c.initialize(ctx)
}

// initialize sends the initialize request
func (c *Client) initialize(ctx context.Context) error {
	result, err := c.sendRequest(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities": map[string]any{
			"roots": map[string]any{
				"listChanged": true,
			},
		},
		"clientInfo": map[string]any{
			"name":    "aztec",
			"version": "7.0.0",
		},
	})
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}

	// Parse server info
	data, _ := json.Marshal(result)
	if err := json.Unmarshal(data, &c.serverInfo); err != nil {
		c.serverInfo = &ServerInfo{Name: c.config.Name}
	}

	// Send initialized notification
	_, _ = c.sendNotification(ctx, "notifications/initialized", nil)

	c.connected = true
	return nil
}

// Disconnect closes the connection
func (c *Client) Disconnect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil
	}

	// Send shutdown notification
	_, _ = c.sendNotification(ctx, "notifications/shutdown", nil)

	if c.cmd != nil {
		c.cmd.Process.Kill()
	}

	c.connected = false
	return nil
}

// ListTools returns available tools from the server
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil, fmt.Errorf("not connected")
	}

	result, err := c.sendRequest(ctx, "tools/list", nil)
	if err != nil {
		return nil, err
	}

	// Parse tools from result
	toolsData, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid tools response")
	}

	toolsArray, ok := toolsData["tools"].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid tools array")
	}

	var tools []Tool
	for _, t := range toolsArray {
		data, _ := json.Marshal(t)
		var tool Tool
		if err := json.Unmarshal(data, &tool); err != nil {
			continue
		}
		tools = append(tools, tool)
	}

	c.tools = tools
	return tools, nil
}

// CallTool invokes a tool on the server
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil, fmt.Errorf("not connected")
	}

	result, err := c.sendRequest(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return nil, err
	}

	// Parse result
	resultMap, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid tool result")
	}

	return resultMap, nil
}

// ListResources returns available resources
func (c *Client) ListResources(ctx context.Context) ([]Resource, error) {
	result, err := c.sendRequest(ctx, "resources/list", nil)
	if err != nil {
		return nil, err
	}

	resourcesData, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid resources response")
	}

	resourcesArray, ok := resourcesData["resources"].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid resources array")
	}

	var resources []Resource
	for _, r := range resourcesArray {
		data, _ := json.Marshal(r)
		var resource Resource
		if err := json.Unmarshal(data, &resource); err != nil {
			continue
		}
		resources = append(resources, resource)
	}

	return resources, nil
}

// ReadResource reads a resource by URI
func (c *Client) ReadResource(ctx context.Context, uri string) (string, error) {
	result, err := c.sendRequest(ctx, "resources/read", map[string]any{
		"uri": uri,
	})
	if err != nil {
		return "", err
	}

	resultMap, ok := result.(map[string]any)
	if !ok {
		return "", fmt.Errorf("invalid resource result")
	}

	contents, ok := resultMap["contents"].([]any)
	if !ok || len(contents) == 0 {
		return "", fmt.Errorf("no content in resource")
	}

	content, ok := contents[0].(map[string]any)
	if !ok {
		return "", fmt.Errorf("invalid content")
	}

	if text, ok := content["text"].(string); ok {
		return text, nil
	}

	return "", fmt.Errorf("unsupported content type")
}

// ListPrompts returns available prompts
func (c *Client) ListPrompts(ctx context.Context) ([]Prompt, error) {
	result, err := c.sendRequest(ctx, "prompts/list", nil)
	if err != nil {
		return nil, err
	}

	promptsData, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid prompts response")
	}

	promptsArray, ok := promptsData["prompts"].([]any)
	if !ok {
		return nil, fmt.Errorf("invalid prompts array")
	}

	var prompts []Prompt
	for _, p := range promptsArray {
		data, _ := json.Marshal(p)
		var prompt Prompt
		if err := json.Unmarshal(data, &prompt); err != nil {
			continue
		}
		prompts = append(prompts, prompt)
	}

	return prompts, nil
}

// GetPrompt gets a prompt with arguments
func (c *Client) GetPrompt(ctx context.Context, name string, args map[string]string) (string, error) {
	result, err := c.sendRequest(ctx, "prompts/get", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return "", err
	}

	resultMap, ok := result.(map[string]any)
	if !ok {
		return "", fmt.Errorf("invalid prompt result")
	}

	messages, ok := resultMap["messages"].([]any)
	if !ok || len(messages) == 0 {
		return "", fmt.Errorf("no messages in prompt")
	}

	var content string
	for _, m := range messages {
		msg, ok := m.(map[string]any)
		if !ok {
			continue
		}
		msgContent, ok := msg["content"].(map[string]any)
		if !ok {
			continue
		}
		if text, ok := msgContent["text"].(string); ok {
			content += text + "\n"
		}
	}

	return content, nil
}

// Ping checks if the server is alive
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.sendRequest(ctx, MethodPing, nil)
	return err
}

// sendRequest sends a JSON-RPC request and waits for response
func (c *Client) sendRequest(ctx context.Context, method string, params any) (any, error) {
	c.idCounter++
	id := c.idCounter

	request := JSONRPCRequest{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Method:  method,
		Params:  params,
	}

	switch c.config.Type {
	case "stdio":
		return c.sendStdioRequest(ctx, request)
	case "http", "sse":
		return c.sendHTTPRequest(ctx, request)
	default:
		return nil, fmt.Errorf("unknown server type")
	}
}

// sendNotification sends a JSON-RPC notification (no response expected)
func (c *Client) sendNotification(ctx context.Context, method string, params any) (any, error) {
	notification := JSONRPCNotification{
		JSONRPC: JSONRPCVersion,
		Method:  method,
		Params:  params,
	}

	switch c.config.Type {
	case "stdio":
		data, _ := json.Marshal(notification)
		_, err := c.cmdStdin.Write(append(data, '\n'))
		return nil, err
	case "http", "sse":
		// HTTP notifications are fire-and-forget
		data, _ := json.Marshal(notification)
		req, _ := http.NewRequestWithContext(ctx, "POST", c.config.URL, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range c.config.Headers {
			req.Header.Set(k, v)
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		resp.Body.Close()
		return nil, nil
	}
	return nil, nil
}

// sendStdioRequest sends a request via stdio
func (c *Client) sendStdioRequest(ctx context.Context, request JSONRPCRequest) (any, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	_, err = c.cmdStdin.Write(append(data, '\n'))
	if err != nil {
		return nil, err
	}

	// Read response
	line, err := c.cmdStdout.ReadBytes('\n')
	if err != nil {
		return nil, err
	}

	var response JSONRPCResponse
	if err := json.Unmarshal(line, &response); err != nil {
		return nil, err
	}

	if response.Error != nil {
		return nil, fmt.Errorf("RPC error %d: %s", response.Error.Code, response.Error.Message)
	}

	return response.Result, nil
}

// sendHTTPRequest sends a request via HTTP
func (c *Client) sendHTTPRequest(ctx context.Context, request JSONRPCRequest) (any, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.config.URL, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	for k, v := range c.config.Headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP error %d: %s", resp.StatusCode, string(body))
	}

	var response JSONRPCResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, err
	}

	if response.Error != nil {
		return nil, fmt.Errorf("RPC error %d: %s", response.Error.Code, response.Error.Message)
	}

	return response.Result, nil
}

// JSONRPCRequest represents a JSON-RPC 2.0 request
type JSONRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// JSONRPCNotification represents a JSON-RPC 2.0 notification
type JSONRPCNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// JSONRPCResponse represents a JSON-RPC 2.0 response
type JSONRPCResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}

// RPCError represents a JSON-RPC error
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// GetServerInfo returns server information
func (c *Client) GetServerInfo() *ServerInfo {
	return c.serverInfo
}

// GetTools returns cached tools
func (c *Client) GetTools() []Tool {
	return c.tools
}

// IsConnected returns connection status
func (c *Client) IsConnected() bool {
	return c.connected
}
