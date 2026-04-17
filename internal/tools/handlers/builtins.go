// Package handlers provides built-in tool handlers for Aztec.
package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/invopop/jsonschema"
	"github.com/user/aztec/internal/tools"
)

// ShellHandler handles TERMINAL tool execution
type ShellHandler struct {
	workspace      string
	defaultTimeout time.Duration
}

// NewShellHandler creates a new shell handler
func NewShellHandler(workspace string, timeout time.Duration) *ShellHandler {
	return &ShellHandler{
		workspace:    workspace,
		defaultTimeout: timeout,
	}
}

// Name returns the tool name
func (h *ShellHandler) Name() string {
	return "TERMINAL"
}

// Description returns the tool description
func (h *ShellHandler) Description() string {
	return "Execute a shell command in the workspace directory"
}

// Parameters returns the JSON schema for parameters
func (h *ShellHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		// Properties would use orderedmap but we'll keep it simple
		Required: []string{"command"},
	}
}

// Handle executes the shell command
func (h *ShellHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	command, ok := params["command"].(string)
	if !ok || command == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "command parameter is required",
		}, nil
	}

	// For now, return a message that direct execution is needed
	// In a real implementation, this would use the system package
	return &tools.ToolResult{
		Success: false,
		Error:   "TERMINAL execution requires integration with PTY session - use the existing tools.Executor",
	}, nil
}

// NeedsApproval checks if the command requires approval
func (h *ShellHandler) NeedsApproval(params map[string]any) bool {
	command, ok := params["command"].(string)
	if !ok {
		return true
	}

	// Check for dangerous commands
	dangerous := []string{
		"rm -rf /",
		"rm -rf ~",
		"format",
		"mkfs",
		"dd if=",
		":(){:|:&};:",
	}

	for _, d := range dangerous {
		if strings.Contains(command, d) {
			return true
		}
	}

	// Commands that modify files typically need approval
	modifyCommands := []string{"rm", "mv", "cp", "del", "copy", "move", "mkdir"}
	for _, mc := range modifyCommands {
		if strings.HasPrefix(command, mc+" ") || strings.HasPrefix(command, mc+"	") {
			return true
		}
	}

	return false
}

// IsReadOnly returns true if the tool doesn't modify state
func (h *ShellHandler) IsReadOnly() bool {
	return false // Shell commands can modify state
}

// File handlers

// ReadFileHandler handles READ_FILE tool execution
type ReadFileHandler struct {
	workspace string
}

// NewReadFileHandler creates a new read file handler
func NewReadFileHandler(workspace string) *ReadFileHandler {
	return &ReadFileHandler{workspace: workspace}
}

func (h *ReadFileHandler) Name() string { return "READ_FILE" }
func (h *ReadFileHandler) Description() string { return "Read the contents of a file" }
func (h *ReadFileHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"path"},
	}
}

func (h *ReadFileHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	path, ok := params["path"].(string)
	if !ok || path == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "path parameter is required",
		}, nil
	}

	absPath := h.resolvePath(path)
	content, err := os.ReadFile(absPath)
	if err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to read file: %v", err),
		}, nil
	}

	return &tools.ToolResult{
		Success: true,
		Content: string(content),
	}, nil
}

func (h *ReadFileHandler) NeedsApproval(params map[string]any) bool {
	return false // Read-only operation
}

func (h *ReadFileHandler) IsReadOnly() bool { return true }

func (h *ReadFileHandler) resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(h.workspace, path)
}

// WriteFileHandler handles WRITE_FILE tool execution
type WriteFileHandler struct {
	workspace string
}

// NewWriteFileHandler creates a new write file handler
func NewWriteFileHandler(workspace string) *WriteFileHandler {
	return &WriteFileHandler{workspace: workspace}
}

func (h *WriteFileHandler) Name() string { return "WRITE_FILE" }
func (h *WriteFileHandler) Description() string { return "Create or overwrite a file with content" }
func (h *WriteFileHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"path", "content"},
	}
}

func (h *WriteFileHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	path, ok1 := params["path"].(string)
	content, ok2 := params["content"].(string)

	if !ok1 || path == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "path parameter is required",
		}, nil
	}
	if !ok2 {
		return &tools.ToolResult{
			Success: false,
			Error:   "content parameter is required",
		}, nil
	}

	absPath := h.resolvePath(path)

	// Create directory if it doesn't exist
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to create directory: %v", err),
		}, nil
	}

	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to write file: %v", err),
		}, nil
	}

	return &tools.ToolResult{
		Success: true,
		Content: fmt.Sprintf("Successfully wrote to %s", absPath),
	}, nil
}

func (h *WriteFileHandler) NeedsApproval(params map[string]any) bool {
	return true // Write operations need approval
}

func (h *WriteFileHandler) IsReadOnly() bool { return false }

func (h *WriteFileHandler) resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(h.workspace, path)
}

// EditHandler handles EDIT tool execution (search and replace)
type EditHandler struct {
	workspace string
}

// NewEditHandler creates a new edit handler
func NewEditHandler(workspace string) *EditHandler {
	return &EditHandler{workspace: workspace}
}

func (h *EditHandler) Name() string { return "EDIT" }
func (h *EditHandler) Description() string { return "Edit a file by searching for text and replacing it" }
func (h *EditHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"path", "old_string", "new_string"},
	}
}

func (h *EditHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	path, ok1 := params["path"].(string)
	oldString, ok2 := params["old_string"].(string)
	newString, ok3 := params["new_string"].(string)

	if !ok1 || path == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "path parameter is required",
		}, nil
	}
	if !ok2 || oldString == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "old_string parameter is required",
		}, nil
	}
	if !ok3 {
		return &tools.ToolResult{
			Success: false,
			Error:   "new_string parameter is required",
		}, nil
	}

	absPath := h.resolvePath(path)

	// Read the file
	content, err := os.ReadFile(absPath)
	if err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to read file: %v", err),
		}, nil
	}

	contentStr := string(content)

	// Find the old string
	matchIndex := strings.Index(contentStr, oldString)
	if matchIndex == -1 {
		return &tools.ToolResult{
			Success: false,
			Error:   "old_string not found in file",
		}, nil
	}

	// Check for multiple matches
	if strings.Count(contentStr, oldString) > 1 {
		return &tools.ToolResult{
			Success: false,
			Error:   "Multiple matches found - please be more specific",
		}, nil
	}

	// Apply the replacement
	newContent := contentStr[:matchIndex] + newString + contentStr[matchIndex+len(oldString):]

	if err := os.WriteFile(absPath, []byte(newContent), 0644); err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to write file: %v", err),
		}, nil
	}

	return &tools.ToolResult{
		Success: true,
		Content: fmt.Sprintf("Successfully edited %s", absPath),
	}, nil
}

func (h *EditHandler) generateDiff(oldStr, newStr, path string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("--- a/%s\n", path))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", path))

	oldLines := strings.Split(oldStr, "\n")
	newLines := strings.Split(newStr, "\n")

	sb.WriteString("@@ -1,+\n")
	sb.WriteString(fmt.Sprintf("-%d +%d @@\n", len(oldLines), len(newLines)))

	for _, line := range oldLines {
		sb.WriteString(fmt.Sprintf("-%s\n", line))
	}
	for _, line := range newLines {
		sb.WriteString(fmt.Sprintf("+%s\n", line))
	}

	return sb.String()
}

func (h *EditHandler) NeedsApproval(params map[string]any) bool {
	return true // Edit operations need approval
}

func (h *EditHandler) IsReadOnly() bool { return false }

func (h *EditHandler) resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(h.workspace, path)
}

// Helper for registering all built-in tools

// RegisterBuiltInTools registers all built-in tool handlers
func RegisterBuiltInTools(registry *tools.ToolRegistry, workspace string, timeout time.Duration) error {
	handlers := []tools.ToolHandler{
		NewShellHandler(workspace, timeout),
		NewReadFileHandler(workspace),
		NewWriteFileHandler(workspace),
		NewEditHandler(workspace),
		// Add more handlers as needed
	}

	for _, handler := range handlers {
		if err := registry.Register(handler); err != nil {
			return fmt.Errorf("failed to register %s: %w", handler.Name(), err)
		}
	}

	return nil
}

// ParamsToJSON converts params map to JSON bytes for storage
func ParamsToJSON(params map[string]any) ([]byte, error) {
	// Convert any nested maps to json.RawMessage for proper JSON storage
	converted := make(map[string]any)
	for k, v := range params {
		switch val := v.(type) {
		case []byte:
			converted[k] = string(val)
		default:
			converted[k] = val
		}
	}
	return json.Marshal(converted)
}
