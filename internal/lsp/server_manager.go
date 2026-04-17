// Package lsp provides Language Server Protocol integration for code intelligence.
package lsp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/invopop/jsonschema"
	"github.com/user/aztec/internal/tools"
)

// ServerManager manages multiple LSP servers
type ServerManager struct {
	mu      sync.RWMutex
	clients map[ServerType]*Client
	configs map[ServerType]*ServerConfig
}

// NewServerManager creates a new LSP server manager
func NewServerManager() *ServerManager {
	return &ServerManager{
		clients: make(map[ServerType]*Client),
		configs: make(map[ServerType]*ServerConfig),
	}
}

// RegisterServer registers an LSP server configuration
func (m *ServerManager) RegisterServer(serverType ServerType, config *ServerConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.configs[serverType] = config
}

// StartServer starts an LSP server
func (m *ServerManager) StartServer(ctx context.Context, serverType ServerType) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	config, ok := m.configs[serverType]
	if !ok {
		return fmt.Errorf("server not configured: %s", serverType)
	}

	if client, exists := m.clients[serverType]; exists && client != nil {
		if client.initialized {
			return nil // Already running
		}
	}

	client := NewClient(config)
	if err := client.Start(ctx); err != nil {
		return err
	}

	m.clients[serverType] = client
	return nil
}

// StopServer stops an LSP server
func (m *ServerManager) StopServer(ctx context.Context, serverType ServerType) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	client, ok := m.clients[serverType]
	if !ok || client == nil {
		return nil
	}

	if err := client.Stop(ctx); err != nil {
		return err
	}

	delete(m.clients, serverType)
	return nil
}

// GetClient returns a client by server type
func (m *ServerManager) GetClient(serverType ServerType) (*Client, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	client, ok := m.clients[serverType]
	return client, ok
}

// AutoStartServers auto-starts servers based on workspace files
func (m *ServerManager) AutoStartServers(ctx context.Context, workspace string) error {
	// Detect project type and start appropriate servers
	if hasGoFiles(workspace) {
		if err := m.StartServer(ctx, ServerGo); err != nil {
			// Server might not be installed, that's ok
			fmt.Printf("Note: gopls not available, Go LSP features disabled\n")
		}
	}

	if hasTSFiles(workspace) {
		if err := m.StartServer(ctx, ServerTypeScript); err != nil {
			fmt.Printf("Note: typescript-language-server not available\n")
		}
	}

	if hasPythonFiles(workspace) {
		if err := m.StartServer(ctx, ServerPython); err != nil {
			fmt.Printf("Note: pyright not available\n")
		}
	}

	if hasRustFiles(workspace) {
		if err := m.StartServer(ctx, ServerRust); err != nil {
			fmt.Printf("Note: rust-analyzer not available\n")
		}
	}

	return nil
}

// StopAllServers stops all LSP servers
func (m *ServerManager) StopAllServers(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for serverType, client := range m.clients {
		if client != nil {
			client.Stop(ctx)
		}
		delete(m.clients, serverType)
	}
}

// GetActiveServers returns list of active server types
func (m *ServerManager) GetActiveServers() []ServerType {
	m.mu.RLock()
	defer m.mu.RUnlock()

	servers := make([]ServerType, 0, len(m.clients))
	for serverType, client := range m.clients {
		if client != nil && client.initialized {
			servers = append(servers, serverType)
		}
	}
	return servers
}

// Helper functions for file detection

func hasGoFiles(workspace string) bool {
	return hasFilesWithExtension(workspace, ".go")
}

func hasTSFiles(workspace string) bool {
	return hasFilesWithExtension(workspace, ".ts") || 
		   hasFilesWithExtension(workspace, ".tsx") ||
		   hasFilesWithExtension(workspace, ".js")
}

func hasPythonFiles(workspace string) bool {
	return hasFilesWithExtension(workspace, ".py")
}

func hasRustFiles(workspace string) bool {
	return hasFilesWithExtension(workspace, ".rs")
}

func hasFilesWithExtension(workspace, ext string) bool {
	found := false
	filepath.Walk(workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ext) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// DefaultServerConfigs returns default configurations for common servers
func DefaultServerConfigs() map[ServerType]*ServerConfig {
	return map[ServerType]*ServerConfig{
		ServerGo: {
			Type:    ServerGo,
			Command: "gopls",
			Args:    []string{},
		},
		ServerTypeScript: {
			Type:    ServerTypeScript,
			Command: "typescript-language-server",
			Args:    []string{"--stdio"},
		},
		ServerPython: {
			Type:    ServerPython,
			Command: "pyright-langserver",
			Args:    []string{"--stdio"},
		},
		ServerRust: {
			Type:    ServerRust,
			Command: "rust-analyzer",
		},
	}
}

// LSPTool provides LSP tools for Aztec
type LSPTool struct {
	manager *ServerManager
}

// NewLSPTool creates a new LSP tool
func NewLSPTool(manager *ServerManager) *LSPTool {
	return &LSPTool{
		manager: manager,
	}
}

// RegisterTools registers LSP tools with a registry
func (t *LSPTool) RegisterTools(registry *tools.ToolRegistry) {
	registry.Register(&GoToDefinitionHandler{manager: t.manager})
	registry.Register(&FindReferencesHandler{manager: t.manager})
	registry.Register(&GetDocumentSymbolsHandler{manager: t.manager})
	registry.Register(&GetHoverHandler{manager: t.manager})
}

// GoToDefinitionHandler handles go-to-definition requests
type GoToDefinitionHandler struct {
	manager *ServerManager
}

func (h *GoToDefinitionHandler) Name() string {
	return "LSP_GO_TO_DEFINITION"
}

func (h *GoToDefinitionHandler) Description() string {
	return "Navigate to the definition of a symbol at the given position"
}

func (h *GoToDefinitionHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"file", "line", "column"},
	}
}

func (h *GoToDefinitionHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	file, _ := params["file"].(string)
	line, _ := params["line"].(float64)
	col, _ := params["column"].(float64)

	if file == "" {
		return &tools.ToolResult{Success: false, Error: "file parameter is required"}, nil
	}

	// Find appropriate server
	client := h.findClientForFile(file)
	if client == nil {
		return &tools.ToolResult{Success: false, Error: "No LSP server available for this file type"}, nil
	}

	uri := "file://" + filepath.ToSlash(file)
	result, err := client.GoToDefinition(ctx, uri, int(line)-1, int(col)-1)
	if err != nil {
		return &tools.ToolResult{Success: false, Error: fmt.Sprintf("LSP error: %v", err)}, nil
	}

	if len(result.Locations) == 0 {
		return &tools.ToolResult{Success: false, Error: "No definition found"}, nil
	}

	loc := result.Locations[0]
	content := fmt.Sprintf("Definition found at %s:%d:%d", loc.URI, loc.Range.Start.Line+1, loc.Range.Start.Character+1)

	return &tools.ToolResult{Success: true, Content: content}, nil
}

func (h *GoToDefinitionHandler) NeedsApproval(params map[string]any) bool {
	return false // Read-only operation
}

func (h *GoToDefinitionHandler) IsReadOnly() bool {
	return true
}

func (h *GoToDefinitionHandler) findClientForFile(file string) *Client {
	ext := strings.ToLower(filepath.Ext(file))
	
	h.manager.mu.RLock()
	defer h.manager.mu.RUnlock()
	
	for _, client := range h.manager.clients {
		if client == nil || !client.initialized {
			continue
		}
		
		// Simple heuristic based on server type
		switch client.config.Type {
		case ServerGo:
			if ext == ".go" {
				return client
			}
		case ServerTypeScript:
			if ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" {
				return client
			}
		case ServerPython:
			if ext == ".py" {
				return client
			}
		case ServerRust:
			if ext == ".rs" {
				return client
			}
		}
	}
	
	return nil
}

// FindReferencesHandler handles find-references requests
type FindReferencesHandler struct {
	manager *ServerManager
}

func (h *FindReferencesHandler) Name() string {
	return "LSP_FIND_REFERENCES"
}

func (h *FindReferencesHandler) Description() string {
	return "Find all references to a symbol at the given position"
}

func (h *FindReferencesHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"file", "line", "column"},
	}
}

func (h *FindReferencesHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	file, _ := params["file"].(string)
	line, _ := params["line"].(float64)
	col, _ := params["column"].(float64)

	if file == "" {
		return &tools.ToolResult{Success: false, Error: "file parameter is required"}, nil
	}

	client := h.findClientForFile(file)
	if client == nil {
		return &tools.ToolResult{Success: false, Error: "No LSP server available for this file type"}, nil
	}

	uri := "file://" + filepath.ToSlash(file)
	locations, err := client.FindReferences(ctx, uri, int(line)-1, int(col)-1, true)
	if err != nil {
		return &tools.ToolResult{Success: false, Error: fmt.Sprintf("LSP error: %v", err)}, nil
	}

	if len(locations) == 0 {
		return &tools.ToolResult{Success: true, Content: "No references found"}, nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Found %d references:\n\n", len(locations)))
	for i, loc := range locations {
		sb.WriteString(fmt.Sprintf("%d. %s:%d:%d\n", i+1, loc.URI, loc.Range.Start.Line+1, loc.Range.Start.Character+1))
	}

	return &tools.ToolResult{Success: true, Content: sb.String()}, nil
}

func (h *FindReferencesHandler) NeedsApproval(params map[string]any) bool {
	return false
}

func (h *FindReferencesHandler) IsReadOnly() bool {
	return true
}

func (h *FindReferencesHandler) findClientForFile(file string) *Client {
	// Same implementation as GoToDefinitionHandler
	ext := strings.ToLower(filepath.Ext(file))
	
	h.manager.mu.RLock()
	defer h.manager.mu.RUnlock()
	
	for _, client := range h.manager.clients {
		if client == nil || !client.initialized {
			continue
		}
		switch client.config.Type {
		case ServerGo:
			if ext == ".go" {
				return client
			}
		case ServerTypeScript:
			if ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" {
				return client
			}
		case ServerPython:
			if ext == ".py" {
				return client
			}
		case ServerRust:
			if ext == ".rs" {
				return client
			}
		}
	}
	
	return nil
}

// GetDocumentSymbolsHandler handles document symbol requests
type GetDocumentSymbolsHandler struct {
	manager *ServerManager
}

func (h *GetDocumentSymbolsHandler) Name() string {
	return "LSP_DOCUMENT_SYMBOLS"
}

func (h *GetDocumentSymbolsHandler) Description() string {
	return "Get all symbols (functions, classes, variables) in a document"
}

func (h *GetDocumentSymbolsHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"file"},
	}
}

func (h *GetDocumentSymbolsHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	file, _ := params["file"].(string)

	if file == "" {
		return &tools.ToolResult{Success: false, Error: "file parameter is required"}, nil
	}

	client := h.findClientForFile(file)
	if client == nil {
		return &tools.ToolResult{Success: false, Error: "No LSP server available for this file type"}, nil
	}

	uri := "file://" + filepath.ToSlash(file)
	symbols, err := client.GetDocumentSymbols(ctx, uri)
	if err != nil {
		return &tools.ToolResult{Success: false, Error: fmt.Sprintf("LSP error: %v", err)}, nil
	}

	if len(symbols) == 0 {
		return &tools.ToolResult{Success: true, Content: "No symbols found"}, nil
	}

	var sb strings.Builder
	sb.WriteString("## Document Symbols\n\n")
	for _, sym := range symbols {
		sb.WriteString(fmt.Sprintf("- **%s** (%s) at line %d\n", sym.Name, sym.Kind, sym.Range.Start.Line+1))
		for _, child := range sym.Children {
			sb.WriteString(fmt.Sprintf("  - **%s** (%s) at line %d\n", child.Name, child.Kind, child.Range.Start.Line+1))
		}
	}

	return &tools.ToolResult{Success: true, Content: sb.String()}, nil
}

func (h *GetDocumentSymbolsHandler) NeedsApproval(params map[string]any) bool {
	return false
}

func (h *GetDocumentSymbolsHandler) IsReadOnly() bool {
	return true
}

func (h *GetDocumentSymbolsHandler) findClientForFile(file string) *Client {
	ext := strings.ToLower(filepath.Ext(file))
	
	h.manager.mu.RLock()
	defer h.manager.mu.RUnlock()
	
	for _, client := range h.manager.clients {
		if client == nil || !client.initialized {
			continue
		}
		switch client.config.Type {
		case ServerGo:
			if ext == ".go" {
				return client
			}
		case ServerTypeScript:
			if ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" {
				return client
			}
		case ServerPython:
			if ext == ".py" {
				return client
			}
		case ServerRust:
			if ext == ".rs" {
				return client
			}
		}
	}
	
	return nil
}

// GetHoverHandler handles hover requests
type GetHoverHandler struct {
	manager *ServerManager
}

func (h *GetHoverHandler) Name() string {
	return "LSP_HOVER"
}

func (h *GetHoverHandler) Description() string {
	return "Get hover information (type, docs) for a symbol at the given position"
}

func (h *GetHoverHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"file", "line", "column"},
	}
}

func (h *GetHoverHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	file, _ := params["file"].(string)
	line, _ := params["line"].(float64)
	col, _ := params["column"].(float64)

	if file == "" {
		return &tools.ToolResult{Success: false, Error: "file parameter is required"}, nil
	}

	client := h.findClientForFile(file)
	if client == nil {
		return &tools.ToolResult{Success: false, Error: "No LSP server available for this file type"}, nil
	}

	uri := "file://" + filepath.ToSlash(file)
	result, err := client.GetHover(ctx, uri, int(line)-1, int(col)-1)
	if err != nil {
		return &tools.ToolResult{Success: false, Error: fmt.Sprintf("LSP error: %v", err)}, nil
	}

	if result == nil || result.Content == "" {
		return &tools.ToolResult{Success: true, Content: "No hover information available"}, nil
	}

	return &tools.ToolResult{Success: true, Content: result.Content}, nil
}

func (h *GetHoverHandler) NeedsApproval(params map[string]any) bool {
	return false
}

func (h *GetHoverHandler) IsReadOnly() bool {
	return true
}

func (h *GetHoverHandler) findClientForFile(file string) *Client {
	ext := strings.ToLower(filepath.Ext(file))
	
	h.manager.mu.RLock()
	defer h.manager.mu.RUnlock()
	
	for _, client := range h.manager.clients {
		if client == nil || !client.initialized {
			continue
		}
		switch client.config.Type {
		case ServerGo:
			if ext == ".go" {
				return client
			}
		case ServerTypeScript:
			if ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" {
				return client
			}
		case ServerPython:
			if ext == ".py" {
				return client
			}
		case ServerRust:
			if ext == ".rs" {
				return client
			}
		}
	}
	
	return nil
}
