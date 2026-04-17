// Package mcp provides Model Context Protocol client for external tool servers.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/invopop/jsonschema"
	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/tool"
	"github.com/user/aztec/internal/tools"
)

// Manager manages multiple MCP server connections
type Manager struct {
	mu      sync.RWMutex
	clients map[string]*Client
	config  *config.MCPConfig
}

// NewManager creates a new MCP manager
func NewManager(cfg *config.MCPConfig) *Manager {
	if cfg == nil {
		cfg = &config.MCPConfig{}
	}
	return &Manager{
		clients: make(map[string]*Client),
		config:  cfg,
	}
}

// ConnectAll connects to all configured MCP servers
func (m *Manager) ConnectAll(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.config.Enabled {
		return nil
	}

	var lastErr error
	for _, serverCfg := range m.config.Servers {
		client := NewClient(&ServerConfig{
			Name:    serverCfg.Name,
			Type:    serverCfg.Type,
			Command: serverCfg.Command,
			Args:    serverCfg.Args,
			Env:     serverCfg.Env,
			URL:     serverCfg.URL,
			Headers: serverCfg.Headers,
			Timeout: serverCfg.Timeout,
		})

		if err := client.Connect(ctx); err != nil {
			lastErr = fmt.Errorf("failed to connect to %s: %w", serverCfg.Name, err)
			continue
		}

		m.clients[serverCfg.Name] = client
	}

	return lastErr
}

// DisconnectAll disconnects from all MCP servers
func (m *Manager) DisconnectAll(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var lastErr error
	for name, client := range m.clients {
		if err := client.Disconnect(ctx); err != nil {
			lastErr = fmt.Errorf("failed to disconnect from %s: %w", name, err)
		}
		delete(m.clients, name)
	}

	return lastErr
}

// GetClient returns a client by server name
func (m *Manager) GetClient(name string) (*Client, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	client, ok := m.clients[name]
	return client, ok
}

// ListAllTools returns tools from all connected servers
func (m *Manager) ListAllTools(ctx context.Context) ([]ServerTool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var allTools []ServerTool
	for name, client := range m.clients {
		tools, err := client.ListTools(ctx)
		if err != nil {
			continue
		}
		for _, t := range tools {
			allTools = append(allTools, ServerTool{
				ServerName:  name,
				Tool:        t,
				AztecName:   fmt.Sprintf("mcp__%s__%s", name, t.Name),
			})
		}
	}

	return allTools, nil
}

// CallTool calls a tool on the specified server
func (m *Manager) CallTool(ctx context.Context, serverName, toolName string, args map[string]any) (map[string]any, error) {
	m.mu.RLock()
	client, ok := m.clients[serverName]
	m.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("server not found: %s", serverName)
	}

	return client.CallTool(ctx, toolName, args)
}

// ListAllResources returns resources from all connected servers
func (m *Manager) ListAllResources(ctx context.Context) ([]ServerResource, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var allResources []ServerResource
	for name, client := range m.clients {
		resources, err := client.ListResources(ctx)
		if err != nil {
			continue
		}
		for _, r := range resources {
			allResources = append(allResources, ServerResource{
				ServerName: name,
				Resource:   r,
			})
		}
	}

	return allResources, nil
}

// ReadResource reads a resource from the specified server
func (m *Manager) ReadResource(ctx context.Context, serverName, uri string) (string, error) {
	m.mu.RLock()
	client, ok := m.clients[serverName]
	m.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("server not found: %s", serverName)
	}

	return client.ReadResource(ctx, uri)
}

// ListAllPrompts returns prompts from all connected servers
func (m *Manager) ListAllPrompts(ctx context.Context) ([]ServerPrompt, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var allPrompts []ServerPrompt
	for name, client := range m.clients {
		prompts, err := client.ListPrompts(ctx)
		if err != nil {
			continue
		}
		for _, p := range prompts {
			allPrompts = append(allPrompts, ServerPrompt{
				ServerName: name,
				Prompt:     p,
			})
		}
	}

	return allPrompts, nil
}

// GetPrompt gets a prompt from the specified server
func (m *Manager) GetPrompt(ctx context.Context, serverName, promptName string, args map[string]string) (string, error) {
	m.mu.RLock()
	client, ok := m.clients[serverName]
	m.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("server not found: %s", serverName)
	}

	return client.GetPrompt(ctx, promptName, args)
}

// GetConnectedServers returns list of connected server names
func (m *Manager) GetConnectedServers() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	names := make([]string, 0, len(m.clients))
	for name := range m.clients {
		names = append(names, name)
	}
	return names
}

// GetServerCount returns the number of connected servers
func (m *Manager) GetServerCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clients)
}

// ServerTool represents a tool from an MCP server
type ServerTool struct {
	ServerName string `json:"server_name"`
	Tool       Tool   `json:"tool"`
	AztecName  string `json:"aztec_name"`
}

// ServerResource represents a resource from an MCP server
type ServerResource struct {
	ServerName string   `json:"server_name"`
	Resource   Resource `json:"resource"`
}

// ServerPrompt represents a prompt from an MCP server
type ServerPrompt struct {
	ServerName string `json:"server_name"`
	Prompt     Prompt `json:"prompt"`
}

// ToolBridge bridges MCP tools to Aztec's tool registry
type ToolBridge struct {
	mu          sync.RWMutex
	manager     *Manager
	aztecTools  map[string]ServerTool
}

// NewToolBridge creates a new tool bridge
func NewToolBridge(manager *Manager) *ToolBridge {
	return &ToolBridge{
		manager:    manager,
		aztecTools: make(map[string]ServerTool),
	}
}

// SyncTools synchronizes MCP tools with Aztec registry
func (b *ToolBridge) SyncTools(ctx context.Context, registry *tool.ToolRegistry) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	serverTools, err := b.manager.ListAllTools(ctx)
	if err != nil {
		return err
	}

	// Clear old tools
	b.aztecTools = make(map[string]ServerTool)

	// Register new tools
	for _, serverTool := range serverTools {
		b.aztecTools[serverTool.AztecName] = serverTool
		
		// Create adapter tool
		adapter := &MCPToolAdapter{
			serverName: serverTool.ServerName,
			toolName:   serverTool.Tool.Name,
			aztecName:  serverTool.AztecName,
			manager:    b.manager,
			schema:     serverTool.Tool.InputSchema,
		}
		
		// Note: We'd need to adapt to the tools.ToolHandler interface
		// For now, we'll store the tools and they can be accessed via the bridge
		_ = adapter
		_ = registry
	}

	return nil
}

// MCPToolAdapter adapts an MCP tool to Aztec's tools.ToolHandler interface
type MCPToolAdapter struct {
	serverName string
	toolName   string
	aztecName  string
	manager    *Manager
	schema     json.RawMessage
}

// Name returns the tool name
func (a *MCPToolAdapter) Name() string {
	return a.aztecName
}

// Description returns the tool description
func (a *MCPToolAdapter) Description() string {
	return fmt.Sprintf("MCP tool %s from server %s", a.toolName, a.serverName)
}

// Parameters returns the input schema
func (a *MCPToolAdapter) Parameters() *jsonschema.Schema {
	if len(a.schema) == 0 {
		return &jsonschema.Schema{Type: "object"}
	}

	var schema jsonschema.Schema
	if err := json.Unmarshal(a.schema, &schema); err != nil {
		return &jsonschema.Schema{Type: "object"}
	}
	return &schema
}

// Handle calls the MCP tool
func (a *MCPToolAdapter) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	result, err := a.manager.CallTool(ctx, a.serverName, a.toolName, params)
	if err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	// Convert result to content
	content, _ := json.MarshalIndent(result, "", "  ")

	return &tools.ToolResult{
		Success: true,
		Content: string(content),
	}, nil
}

// NeedsApproval returns true for MCP tools
func (a *MCPToolAdapter) NeedsApproval(params map[string]any) bool {
	return true
}

// IsReadOnly returns false (MCP tools may have side effects)
func (a *MCPToolAdapter) IsReadOnly() bool {
	return false
}
