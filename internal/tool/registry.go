package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/invopop/jsonschema"
)

// ToolRegistry manages registered tools
type ToolRegistry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

// NewToolRegistry creates a new tool registry
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]Tool),
	}
}

// Register adds a tool to the registry
func (r *ToolRegistry) Register(t Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := t.Name()
	if name == "" {
		return ErrToolNameRequired
	}

	r.tools[name] = t
	return nil
}

// Get retrieves a tool by name
func (r *ToolRegistry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// List returns all registered tools
func (r *ToolRegistry) List() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		tools = append(tools, t)
	}
	return tools
}

// GetToolDescriptions returns tool descriptions for LLM prompts
func (r *ToolRegistry) GetToolDescriptions() []ToolDescription {
	r.mu.RLock()
	defer r.mu.RUnlock()

	descriptions := make([]ToolDescription, 0, len(r.tools))
	for _, t := range r.tools {
		descriptions = append(descriptions, ToolDescription{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.InputSchema(),
		})
	}
	return descriptions
}

// ToolDescription is a lightweight tool description for LLM prompts
type ToolDescription struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Parameters  *jsonschema.Schema `json:"parameters"`
}

// Execute runs a tool with streaming support
func (r *ToolRegistry) Execute(
	ctx context.Context,
	toolName string,
	params map[string]any,
	outputChan chan<- ToolOutputEvent,
) (*ToolResult, error) {
	r.mu.RLock()
	t, ok := r.tools[toolName]
	r.mu.RUnlock()

	if !ok {
		return nil, ErrToolNotFound
	}

	return t.Execute(ctx, params, outputChan)
}

// ExecuteWithResult runs a tool and collects all output events
func (r *ToolRegistry) ExecuteWithResult(
	ctx context.Context,
	toolName string,
	params map[string]any,
) (*ToolResult, error) {
	r.mu.RLock()
	t, ok := r.tools[toolName]
	r.mu.RUnlock()

	if !ok {
		return nil, ErrToolNotFound
	}

	// Create output channel and collect events
	outputChan := make(chan ToolOutputEvent, 100)
	defer close(outputChan)

	result, err := t.Execute(ctx, params, outputChan)
	if err != nil {
		return nil, err
	}

	// Collect all events
	events := make([]ToolOutputEvent, 0)
	for {
		select {
		case event, ok := <-outputChan:
			if !ok {
				return result, nil
			}
			events = append(events, event)
		case <-ctx.Done():
			return result, ctx.Err()
		}
	}
}

// GetReadOnlyTools returns all read-only tools
func (r *ToolRegistry) GetReadOnlyTools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make([]Tool, 0)
	for _, t := range r.tools {
		if t.IsReadOnly() {
			tools = append(tools, t)
		}
	}
	return tools
}

// GetWritableTools returns all tools that can modify state
func (r *ToolRegistry) GetWritableTools() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make([]Tool, 0)
	for _, t := range r.tools {
		if !t.IsReadOnly() {
			tools = append(tools, t)
		}
	}
	return tools
}

// Errors
var (
	ErrToolNameRequired = fmt.Errorf("tool name is required")
	ErrToolNotFound     = fmt.Errorf("tool not found")
)

// Helper to convert ToolResult to JSON for LLM
func ToolResultToJSON(result *ToolResult) (string, error) {
	data, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
