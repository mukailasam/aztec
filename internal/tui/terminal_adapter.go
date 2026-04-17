package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/user/aztec/internal/tools"
	"github.com/user/aztec/internal/tui/components"
)

// terminalAdapter bridges the TUI and engine
type terminalAdapter struct {
	model *Model
}

func newTerminalAdapter(model *Model) *terminalAdapter {
	return &terminalAdapter{model: model}
}

// PrintThought displays the agent's thought
func (t *terminalAdapter) PrintThought(thought string) {
	t.model.thought = thought
	
	// Add thought to messages as a tool box
	toolBox := &components.ToolBox{
		Thought:  thought,
		MaxWidth: t.model.width - 4,
	}
	t.model.messages = append(t.model.messages, Message{
		Role:      "tool_thought",
		Content:   toolBox.Render(),
		Timestamp: time.Now(),
	})
}

// PrintToolCall displays a tool being executed
func (t *terminalAdapter) PrintToolCall(toolType string, details string) {
	t.model.agentState = AgentState(toolType)
	t.model.currentTool = &tools.ToolCall{
		Type: tools.ToolType(toolType),
		Path: details,
	}
	t.model.toolResult = nil

	// Update loading state based on tool type
	if t.model.loadingState != nil {
		state := "working"
		switch toolType {
		case "READ_FILE":
			state = "reading"
		case "WRITE_FILE":
			state = "writing"
		case "EDIT":
			state = "editing"
		case "TERMINAL":
			state = "shell"
		case "GLOB", "GREP":
			state = "searching"
		}
		t.model.loadingState.SetState(state)
	}
	
	// Create tool box for display
	toolBox := &components.ToolBox{
		ToolType: toolType,
		Path:     details,
		MaxWidth: t.model.width - 4,
	}
	
	// Extract command if TERMINAL tool
	if toolType == "TERMINAL" {
		toolBox.Command = details
	}
	
	// Add to messages
	t.model.messages = append(t.model.messages, Message{
		Role:      "tool_call",
		Content:   toolBox.Render(),
		Timestamp: time.Now(),
	})
}

// PrintToolSuccess displays successful tool execution
func (t *terminalAdapter) PrintToolSuccess(toolType string, message string) {
	t.model.toolResult = &tools.ToolResult{
		Success: true,
		Content: message,
	}
	
	// Update last tool message with success
	if len(t.model.messages) > 0 {
		lastMsg := &t.model.messages[len(t.model.messages)-1]
		if lastMsg.Role == "tool_call" {
			// Re-render with success
			toolBox := &components.ToolBox{
				ToolType: toolType,
				Path:     t.model.currentTool.Path,
				Command:  t.model.currentTool.Command,
				Output:   message,
				Success:  true,
				MaxWidth: t.model.width - 4,
			}
			lastMsg.Content = toolBox.Render()
		}
	}
}

// PrintToolError displays tool execution error
func (t *terminalAdapter) PrintToolError(toolType string, err error) {
	t.model.toolResult = &tools.ToolResult{
		Success: false,
		Error:   err.Error(),
	}
	
	// Update last tool message with error
	if len(t.model.messages) > 0 {
		lastMsg := &t.model.messages[len(t.model.messages)-1]
		if lastMsg.Role == "tool_call" {
			// Re-render with error
			toolBox := &components.ToolBox{
				ToolType: toolType,
				Path:     t.model.currentTool.Path,
				Command:  t.model.currentTool.Command,
				Error:    err.Error(),
				MaxWidth: t.model.width - 4,
			}
			lastMsg.Content = toolBox.Render()
		}
	}
}

// PrintError displays an error message
func (t *terminalAdapter) PrintError(format string, args ...interface{}) {
	t.model.response = fmt.Sprintf(format, args...)
}

// PrintWarning displays a warning
func (t *terminalAdapter) PrintWarning(format string, args ...interface{}) {
	t.model.response = fmt.Sprintf("⚠️ "+format, args...)
}

// PrintInfo displays info
func (t *terminalAdapter) PrintInfo(format string, args ...interface{}) {
	t.model.response = fmt.Sprintf("ℹ️ "+format, args...)
}

// PrintSuccess displays success
func (t *terminalAdapter) PrintSuccess(format string, args ...interface{}) {
	t.model.response = fmt.Sprintf("✅ "+format, args...)
}

// PrintDebug displays debug info (only in verbose mode)
func (t *terminalAdapter) PrintDebug(format string, args ...interface{}) {
	// Only show if verbose mode enabled
}

// PrintResponse displays the agent's response
func (t *terminalAdapter) PrintResponse(content string) {
	t.model.response = content
}

// PrintSessionSummary displays session summary
func (t *terminalAdapter) PrintSessionSummary(sessionID string, duration time.Duration, turns int, apiCalls int, toolCalls int, successCount, failCount, confirmations int) {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n%s\n", lipgloss.NewStyle().Bold(true).Render("Session Summary")))
	sb.WriteString(fmt.Sprintf("  Duration:  %v\n", duration.Round(time.Second)))
	sb.WriteString(fmt.Sprintf("  Turns:     %d\n", turns))
	sb.WriteString(fmt.Sprintf("  API Calls: %d\n", apiCalls))
	sb.WriteString(fmt.Sprintf("  Tools:     %d (%d✓ %d✗)\n", toolCalls, successCount, failCount))
	t.model.response = sb.String()
}

// FormatCode formats code
func (t *terminalAdapter) FormatCode(code, language string) string {
	return fmt.Sprintf("```%s\n%s\n```", language, code)
}

// Prompt returns the prompt string
func (t *terminalAdapter) Prompt() string {
	return "> "
}

// Confirm asks for user confirmation
func (t *terminalAdapter) Confirm(action string) bool {
	// For now, auto-confirm. In future, show dialog and wait for input
	return true
}

// ShowHelp displays help
func (t *terminalAdapter) ShowHelp() {
	t.model.response = `
Aztec v3.0 Help:
  @path/to/file  - Reference a file
  Tab            - Autocomplete
  ↑/↓            - Command history
  /              - Command menu
  Ctrl+C         - Cancel
  Ctrl+L         - Clear screen
  Esc            - Close menu
`
}

// ShowStatus displays status
func (t *terminalAdapter) ShowStatus(sessionID string, turns int, memoryUsage string) {
	// Status shown in header
}

// ClearScreen clears the screen
func (t *terminalAdapter) ClearScreen() {
	t.model.response = ""
	t.model.messages = nil
}

// Colors returns color scheme
func (t *terminalAdapter) Colors() *Colors {
	return DefaultColors()
}
