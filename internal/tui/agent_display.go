package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/user/aztec/internal/syntax"
)

// AgentState represents the current agent activity
type AgentState string

const (
	StateThinking   AgentState = "thinking"
	StateReading    AgentState = "reading"
	StateWriting    AgentState = "writing"
	StateEditing    AgentState = "editing"
	StateExecuting  AgentState = "executing"
	StateSearching  AgentState = "searching"
	StateComplete   AgentState = "complete"
)

// ToolDisplay represents a tool execution display
type ToolDisplay struct {
	ToolName    string
	Status      string // "running", "success", "error"
	Path        string
	Content     string
	OldContent  string
	NewContent  string
	Command     string
	Output      string
	Error       string
	DiffAdded   []string
	DiffRemoved []string
	Highlighter *syntax.Highlighter // Syntax highlighter
}

// Styles for agent display
var (
	toolTagStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Padding(0, 1)

	writeFileTagStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#000000")).
				Background(lipgloss.Color("#00FF00")).
				Padding(0, 1)

	readFileTagStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("#000000")).
				Background(lipgloss.Color("#00D4FF")).
				Padding(0, 1)

	editTagStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(lipgloss.Color("#FFA500")).
			Padding(0, 1)

	shellTagStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#800080")).
			Padding(0, 1)

	searchTagStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(lipgloss.Color("#FFFF00")).
			Padding(0, 1)

	thinkTagStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#7D56F4")).
			Padding(0, 1)

	contentBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#444444")).
			Padding(1).
			MarginTop(1)

	successBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#00FF00")).
			Padding(1).
			MarginTop(1)

	errorBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#FF5555")).
			Padding(1).
			MarginTop(1)

	diffAddedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF00")).
			Background(lipgloss.Color("#004400"))

	diffRemovedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Background(lipgloss.Color("#440000"))

	pathStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00D4FF")).
			Bold(true)

	outputStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#CCCCCC")).
			MarginLeft(2)
)

// RenderAgentState renders the current agent activity
func RenderAgentState(state AgentState, display *ToolDisplay, width int) string {
	var b strings.Builder

	switch state {
	case StateThinking:
		b.WriteString(renderThinking(display, width))
	case StateReading:
		b.WriteString(renderReadFile(display, width))
	case StateWriting:
		b.WriteString(renderWriteFile(display, width))
	case StateEditing:
		b.WriteString(renderEdit(display, width))
	case StateExecuting:
		b.WriteString(renderShell(display, width))
	case StateSearching:
		b.WriteString(renderSearch(display, width))
	case StateComplete:
		b.WriteString(renderComplete(display, width))
	}

	return b.String()
}

// renderThinking shows the agent's thought process
func renderThinking(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(thinkTagStyle.Render("⚡ THINKING"))
	b.WriteString("\n\n")

	if display.Content != "" {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA")).
			Italic(true).
			Width(width).
			Render(display.Content))
	} else {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA")).
			Render("  ⠋ Analyzing request..."))
	}

	return b.String()
}

// renderReadFile shows file reading with content preview
func renderReadFile(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(readFileTagStyle.Render(fmt.Sprintf("📖 READ %s", display.Path)))
	b.WriteString("\n")
	
	content := display.Content
	if display.Highlighter != nil {
		content = display.Highlighter.HighlightByPath(display.Content, display.Path, width)
	}
	
	b.WriteString(contentBoxStyle.Width(width).Render(
		truncateContent(content, 15),
	))

	if display.Status == "success" {
		b.WriteString("\n")
		b.WriteString(successBoxStyle.Width(width).Render(
			fmt.Sprintf("✓ Successfully read %s", pathStyle.Render(display.Path)),
		))
	} else if display.Status == "error" {
		b.WriteString("\n")
		b.WriteString(errorBoxStyle.Width(width).Render(
			fmt.Sprintf("✗ Error: %s", display.Error),
		))
	}

	return b.String()
}

// renderWriteFile shows file writing with content
func renderWriteFile(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(writeFileTagStyle.Render(fmt.Sprintf("✎ WRITE %s", display.Path)))
	b.WriteString("\n")

	content := display.Content
	if display.Highlighter != nil {
		content = display.Highlighter.HighlightByPath(display.Content, display.Path, width)
	}
	
	if content != "" {
		b.WriteString(contentBoxStyle.Width(width).Render(
			content,
		))
	}

	if display.Status == "success" {
		b.WriteString("\n")
		b.WriteString(successBoxStyle.Width(width).Render(
			fmt.Sprintf("✓ Successfully wrote %s", pathStyle.Render(display.Path)),
		))
	} else if display.Status == "error" {
		b.WriteString("\n")
		b.WriteString(errorBoxStyle.Width(width).Render(
			fmt.Sprintf("✗ Error: %s", display.Error),
		))
	}

	return b.String()
}

// renderEdit shows diff with red for removed, green for added
func renderEdit(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(editTagStyle.Render(fmt.Sprintf("✏️ EDIT %s", display.Path)))
	b.WriteString("\n\n")

	// Show removed content
	if len(display.DiffRemoved) > 0 {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Render("  REMOVED:"))
		b.WriteString("\n")
		for _, line := range display.DiffRemoved {
			b.WriteString(diffRemovedStyle.Render(fmt.Sprintf("- %s", line)))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// Show added content
	if len(display.DiffAdded) > 0 {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF00")).
			Render("  ADDED:"))
		b.WriteString("\n")
		for _, line := range display.DiffAdded {
			b.WriteString(diffAddedStyle.Render(fmt.Sprintf("+ %s", line)))
			b.WriteString("\n")
		}
	}

	if display.Status == "success" {
		b.WriteString("\n")
		b.WriteString(successBoxStyle.Width(width).Render(
			fmt.Sprintf("✓ Successfully edited %s", pathStyle.Render(display.Path)),
		))
	} else if display.Status == "error" {
		b.WriteString("\n")
		b.WriteString(errorBoxStyle.Width(width).Render(
			fmt.Sprintf("✗ Error: %s", display.Error),
		))
	}

	return b.String()
}

// renderShell shows command execution
func renderShell(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(shellTagStyle.Render(fmt.Sprintf("⚡ SHELL %s", display.Command)))
	b.WriteString("\n")

	if display.Output != "" {
		b.WriteString(contentBoxStyle.Width(width).Render(
			outputStyle.Render(display.Output),
		))
	}

	if display.Status == "success" {
		b.WriteString("\n")
		b.WriteString(successBoxStyle.Width(width).Render(
			fmt.Sprintf("✓ Command completed successfully"),
		))
	} else if display.Status == "error" {
		b.WriteString("\n")
		b.WriteString(errorBoxStyle.Width(width).Render(
			fmt.Sprintf("✗ Error: %s", display.Error),
		))
	}

	return b.String()
}

// renderSearch shows search results
func renderSearch(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(searchTagStyle.Render(fmt.Sprintf("🔍 SEARCH")))
	b.WriteString("\n\n")

	if display.Content != "" {
		b.WriteString(contentBoxStyle.Width(width).Render(
			display.Content,
		))
	}

	if display.Status == "success" {
		b.WriteString("\n")
		b.WriteString(successBoxStyle.Width(width).Render(
			fmt.Sprintf("✓ Found %d matches", strings.Count(display.Content, "\n")+1),
		))
	}

	return b.String()
}

// renderComplete shows task completion
func renderComplete(display *ToolDisplay, width int) string {
	var b strings.Builder

	b.WriteString(lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#00FF00")).
		Render("✅ TASK COMPLETE"))
	b.WriteString("\n\n")

	if display.Content != "" {
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA")).
			Width(width).
			Render(display.Content))
	}

	return b.String()
}

// Helper functions

func truncateContent(content string, maxLines int) string {
	lines := strings.Split(content, "\n")
	if len(lines) <= maxLines {
		return content
	}

	var b strings.Builder
	for i := 0; i < maxLines; i++ {
		b.WriteString(lines[i])
		b.WriteString("\n")
	}
	b.WriteString("\n  ... (truncated)")
	return b.String()
}

// CreateToolDisplay creates a tool display from tool execution data
func CreateToolDisplay(toolName, path, content, oldContent, newContent, command, output, errorStr string) *ToolDisplay {
	display := &ToolDisplay{
		ToolName:   toolName,
		Path:       path,
		Content:    content,
		OldContent: oldContent,
		NewContent: newContent,
		Command:    command,
		Output:     output,
		Error:      errorStr,
		Highlighter: syntax.NewHighlighter(), // Create highlighter
	}

	// Calculate diff for edits
	if toolName == "EDIT" && oldContent != "" && newContent != "" {
		display.DiffRemoved = extractRemovedLines(oldContent, newContent)
		display.DiffAdded = extractAddedLines(oldContent, newContent)
	}

	return display
}

func extractRemovedLines(old, new string) []string {
	oldLines := strings.Split(old, "\n")
	newLines := strings.Split(new, "\n")
	
	var removed []string
	oldMap := make(map[string]bool)
	for _, line := range newLines {
		oldMap[line] = true
	}
	
	for _, line := range oldLines {
		if !oldMap[line] && strings.TrimSpace(line) != "" {
			removed = append(removed, line)
		}
	}
	
	return removed
}

func extractAddedLines(old, new string) []string {
	oldLines := strings.Split(old, "\n")
	newLines := strings.Split(new, "\n")
	
	var added []string
	oldMap := make(map[string]bool)
	for _, line := range oldLines {
		oldMap[line] = true
	}
	
	for _, line := range newLines {
		if !oldMap[line] && strings.TrimSpace(line) != "" {
			added = append(added, line)
		}
	}
	
	return added
}
