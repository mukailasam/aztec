// Package tool provides a declarative tool system with streaming support.
// Inspired by OpenClaude's Tool.ts but Go-idiomatic with channels.
package tool

import (
	"context"
	"encoding/json"
	"time"

	"github.com/invopop/jsonschema"
)

// OutputType represents the type of streaming output
type OutputType string

const (
	OutputStdout   OutputType = "stdout"
	OutputStderr   OutputType = "stderr"
	OutputProgress OutputType = "progress"
	OutputMetadata OutputType = "metadata"
)

// ToolOutputEvent represents a streaming output event
type ToolOutputEvent struct {
	Type      OutputType `json:"type"`
	Content   string     `json:"content"`
	Timestamp time.Time  `json:"timestamp"`
}

// ToolResult enhanced with streaming support and metadata
type ToolResult struct {
	Success      bool              `json:"success"`
	Content      string            `json:"content,omitempty"`
	Error        string            `json:"error,omitempty"`
	Duration     time.Duration     `json:"duration"`
	Path         string            `json:"path,omitempty"`
	Modified     bool              `json:"modified,omitempty"`
	OutputEvents []ToolOutputEvent `json:"output_events,omitempty"`
	Metadata     map[string]any    `json:"metadata,omitempty"`
}

// InterruptBehavior defines what happens when user interrupts
type InterruptBehavior int

const (
	InterruptCancel InterruptBehavior = iota // Stop and discard
	InterruptBlock                           // Wait for completion
)

func (b InterruptBehavior) String() string {
	switch b {
	case InterruptCancel:
		return "cancel"
	case InterruptBlock:
		return "block"
	default:
		return "unknown"
	}
}

// PermissionDecision represents a permission decision
type PermissionDecision string

const (
	PermissionAllow PermissionDecision = "allow"
	PermissionAsk   PermissionDecision = "ask"
	PermissionDeny  PermissionDecision = "deny"
)

// ToolContext contains context for tool execution
type ToolContext struct {
	Workspace    string
	ApprovalMode string
	SessionID    string
}

// Tool interface with streaming support - the core contract for all tools
type Tool interface {
	// Basic metadata
	Name() string
	Description() string
	InputSchema() *jsonschema.Schema

	// Execution with streaming
	Execute(ctx context.Context, params map[string]any,
		outputChan chan<- ToolOutputEvent) (*ToolResult, error)

	// Permission classification
	IsReadOnly() bool
	IsDestructive() bool
	InterruptBehavior() InterruptBehavior

	// Permission checking
	CheckPermission(params map[string]any, ctx ToolContext) PermissionDecision

	// UI rendering hints
	GetSummary(params map[string]any) string
	GetActivityDescription(params map[string]any) string
}

// BaseTool provides common functionality for tools
type BaseTool struct {
	name        string
	description string
	inputSchema *jsonschema.Schema
	isReadOnly  bool
}

// Name returns the tool name
func (b *BaseTool) Name() string {
	return b.name
}

// Description returns the tool description
func (b *BaseTool) Description() string {
	return b.description
}

// InputSchema returns the input schema
func (b *BaseTool) InputSchema() *jsonschema.Schema {
	return b.inputSchema
}

// IsReadOnly returns whether the tool is read-only
func (b *BaseTool) IsReadOnly() bool {
	return b.isReadOnly
}

// IsDestructive returns whether the tool is destructive (default: false)
func (b *BaseTool) IsDestructive() bool {
	return false
}

// InterruptBehavior returns the interrupt behavior (default: block)
func (b *BaseTool) InterruptBehavior() InterruptBehavior {
	return InterruptBlock
}

// CheckPermission returns the default permission decision
func (b *BaseTool) CheckPermission(params map[string]any, ctx ToolContext) PermissionDecision {
	if b.isReadOnly {
		return PermissionAllow
	}
	return PermissionAsk
}

// GetSummary returns a short summary
func (b *BaseTool) GetSummary(params map[string]any) string {
	return b.name
}

// GetActivityDescription returns an activity description
func (b *BaseTool) GetActivityDescription(params map[string]any) string {
	return "Executing " + b.name
}

// Helper function to create JSON schema
// Note: The invopop/jsonschema package uses reflection to generate schemas.
// For manual schema creation, use the pattern from internal/tools/handlers/*.go
func BuildSchema(properties map[string]*jsonschema.Schema, required []string) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:     "object",
		Required: required,
		// Properties are typically generated via reflection or added via custom marshaling
		// For manual property definition, see internal/tools/handlers/*.go examples
	}
}

// Helper function to create string property
func StringProperty(description string) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "string",
		Description: description,
	}
}

// Helper function to create boolean property
func BooleanProperty(description string) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "boolean",
		Description: description,
	}
}

// Helper function to create integer property
func IntegerProperty(description string) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "integer",
		Description: description,
	}
}

// Helper function to create array property
func ArrayProperty(description string, items *jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "array",
		Description: description,
		Items:       items,
	}
}

// Helper function to create object property
func ObjectProperty(description string, properties map[string]*jsonschema.Schema) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "object",
		Description: description,
		// Properties are typically generated via reflection
	}
}

// Helper function to create number property
func NumberProperty(description string) *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:        "number",
		Description: description,
	}
}

// ToolResult helpers

// NewToolResultSuccess creates a successful tool result
func NewToolResultSuccess(content string) *ToolResult {
	return &ToolResult{
		Success: true,
		Content: content,
	}
}

// NewToolResultError creates an error tool result
func NewToolResultError(err string) *ToolResult {
	return &ToolResult{
		Success: false,
		Error:   err,
	}
}

// NewToolResultSuccessWithMetadata creates a successful tool result with metadata
func NewToolResultSuccessWithMetadata(content string, metadata map[string]any) *ToolResult {
	return &ToolResult{
		Success:  true,
		Content:  content,
		Metadata: metadata,
	}
}

// MarshalJSON implements json.Marshaler for ToolResult
func (r *ToolResult) MarshalJSON() ([]byte, error) {
	type Alias ToolResult
	return json.Marshal(&struct {
		*Alias
	}{
		Alias: (*Alias)(r),
	})
}
