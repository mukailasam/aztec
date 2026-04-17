// Package tools provides a type-safe, extensible tool registry system.
// Inspired by codex's tool architecture with Go-native patterns.
package tools

import (
	"context"
	"fmt"
	"sync"

	"github.com/invopop/jsonschema"
)

// ToolHandler is the interface for all tool implementations
type ToolHandler interface {
	// Name returns the tool's unique identifier
	Name() string

	// Description returns a human-readable description
	Description() string

	// Parameters returns the JSON schema for tool parameters
	Parameters() *jsonschema.Schema

	// Handle executes the tool with given parameters
	Handle(ctx context.Context, params map[string]any) (*ToolResult, error)

	// NeedsApproval checks if this tool invocation requires user approval
	NeedsApproval(params map[string]any) bool

	// IsReadOnly returns true if the tool doesn't modify filesystem or state
	IsReadOnly() bool
}

// ToolRegistry manages tool registration and execution
type ToolRegistry struct {
	mu       sync.RWMutex
	handlers map[string]ToolHandler
}

// NewToolRegistry creates a new tool registry
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		handlers: make(map[string]ToolHandler),
	}
}

// Register adds a tool to the registry
func (r *ToolRegistry) Register(handler ToolHandler) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := handler.Name()
	if name == "" {
		return fmt.Errorf("tool name cannot be empty")
	}

	if _, exists := r.handlers[name]; exists {
		return fmt.Errorf("tool '%s' is already registered", name)
	}

	r.handlers[name] = handler
	return nil
}

// Get retrieves a tool by name
func (r *ToolRegistry) Get(name string) (ToolHandler, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	handler, ok := r.handlers[name]
	return handler, ok
}

// List returns all registered tool names
func (r *ToolRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		names = append(names, name)
	}
	return names
}

// Execute runs a tool by name with the given parameters
func (r *ToolRegistry) Execute(ctx context.Context, name string, params map[string]any) (*ToolResult, error) {
	r.mu.RLock()
	handler, ok := r.handlers[name]
	r.mu.RUnlock()

	if !ok {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("unknown tool: %s", name),
		}, nil
	}

	// Validate parameters against schema
	if err := r.validateParams(params, handler.Parameters()); err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("invalid parameters: %v", err),
		}, nil
	}

	// Execute the tool
	return handler.Handle(ctx, params)
}

// GetToolDescriptions returns tool descriptions for LLM prompts
func (r *ToolRegistry) GetToolDescriptions() []ToolDescription {
	r.mu.RLock()
	defer r.mu.RUnlock()

	descriptions := make([]ToolDescription, 0, len(r.handlers))
	for _, handler := range r.handlers {
		descriptions = append(descriptions, ToolDescription{
			Name:        handler.Name(),
			Description: handler.Description(),
			Parameters:  handler.Parameters(),
			ReadOnly:    handler.IsReadOnly(),
		})
	}
	return descriptions
}

// ToolDescription is a lightweight tool description for LLM prompts
type ToolDescription struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Parameters  *jsonschema.Schema   `json:"parameters"`
	ReadOnly    bool                 `json:"read_only"`
}

// CheckApproval checks if a tool invocation requires approval
func (r *ToolRegistry) CheckApproval(name string, params map[string]any) (bool, error) {
	r.mu.RLock()
	handler, ok := r.handlers[name]
	r.mu.RUnlock()

	if !ok {
		return false, fmt.Errorf("unknown tool: %s", name)
	}

	return handler.NeedsApproval(params), nil
}

// IsToolReadOnly checks if a tool is read-only
func (r *ToolRegistry) IsToolReadOnly(name string) (bool, error) {
	r.mu.RLock()
	handler, ok := r.handlers[name]
	r.mu.RUnlock()

	if !ok {
		return false, fmt.Errorf("unknown tool: %s", name)
	}

	return handler.IsReadOnly(), nil
}

// validateParams validates parameters against a JSON schema
func (r *ToolRegistry) validateParams(params map[string]any, schema *jsonschema.Schema) error {
	if schema == nil {
		return nil
	}

	// Check required fields
	for _, required := range schema.Required {
		if _, exists := params[required]; !exists {
			return fmt.Errorf("missing required parameter: %s", required)
		}
	}

	// TODO: Add more comprehensive validation (types, patterns, etc.)
	return nil
}
