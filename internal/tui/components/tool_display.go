// Package components provides reusable TUI components for Aztec.
package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ToolBoxStyles defines styles for tool display
type ToolBoxStyles struct {
	Box            lipgloss.Style
	Header         lipgloss.Style
	ToolName       lipgloss.Style
	Command        lipgloss.Style
	Success        lipgloss.Style
	Error          lipgloss.Style
	Content        lipgloss.Style
	Thought        lipgloss.Style
}

// DefaultToolBoxStyles returns default styles for tool display
func DefaultToolBoxStyles() *ToolBoxStyles {
	return &ToolBoxStyles{
		Box: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#666666")).
			Padding(0, 1).
			Margin(1, 0),
		Header: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#7D56F4")).
			Padding(0, 1),
		ToolName: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#00D9FF")),
		Command: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#AAAAAA")).
			Italic(true),
		Success: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF00")).
			Bold(true),
		Error: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Bold(true),
		Content: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#CCCCCC")).
			MarginLeft(2),
		Thought: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFA500")).
			Italic(true),
	}
}

// ToolBox represents a tool execution display
type ToolBox struct {
	ToolType   string
	Command    string
	Path       string
	Content    string
	Output     string
	Error      string
	Success    bool
	Thought    string
	Styles     *ToolBoxStyles
	MaxWidth   int
}

// Render renders the tool box as a string
func (tb *ToolBox) Render() string {
	if tb.Styles == nil {
		tb.Styles = DefaultToolBoxStyles()
	}

	var sb strings.Builder

	// Add thought if present
	if tb.Thought != "" {
		thoughtBox := lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color("#FFA500")).
			Padding(0, 1).
			MarginBottom(1)

		thoughtContent := fmt.Sprintf("💭 %s", tb.Thought)
		if tb.MaxWidth > 0 {
			thoughtContent = wrapText(thoughtContent, tb.MaxWidth-4)
		}
		
		sb.WriteString(thoughtBox.Render(thoughtContent))
		sb.WriteString("\n")
	}

	// Build header
	header := fmt.Sprintf("⚡ %s", tb.ToolType)
	if tb.Path != "" {
		header += fmt.Sprintf(" → %s", tb.Path)
	}

	headerBox := tb.Styles.Header.Render(header)

	// Build content
	var contentBuilder strings.Builder
	contentBuilder.WriteString(headerBox)
	contentBuilder.WriteString("\n")

	// Add command if present
	if tb.Command != "" {
		cmdDisplay := fmt.Sprintf("$ %s", tb.Command)
		if tb.MaxWidth > 0 {
			cmdDisplay = wrapText(cmdDisplay, tb.MaxWidth-6)
		}
		contentBuilder.WriteString(tb.Styles.Command.Render(cmdDisplay))
		contentBuilder.WriteString("\n")
	}

	// Add output/content if present
	if tb.Output != "" {
		contentBuilder.WriteString("\n")
		output := tb.Output
		if tb.MaxWidth > 0 {
			output = wrapText(output, tb.MaxWidth-6)
		}
		contentBuilder.WriteString(tb.Styles.Content.Render(output))
	}

	if tb.Content != "" {
		contentBuilder.WriteString("\n")
		content := tb.Content
		if tb.MaxWidth > 0 {
			content = wrapText(content, tb.MaxWidth-6)
		}
		contentBuilder.WriteString(tb.Styles.Content.Render(content))
	}

	// Add status
	if tb.Success {
		contentBuilder.WriteString("\n")
		contentBuilder.WriteString(tb.Styles.Success.Render("✓ Completed successfully"))
	} else if tb.Error != "" {
		contentBuilder.WriteString("\n")
		errMsg := fmt.Sprintf("✗ Error: %s", tb.Error)
		if tb.MaxWidth > 0 {
			errMsg = wrapText(errMsg, tb.MaxWidth-6)
		}
		contentBuilder.WriteString(tb.Styles.Error.Render(errMsg))
	}

	// Render with border
	finalContent := contentBuilder.String()
	if tb.MaxWidth > 0 {
		tb.Styles.Box = tb.Styles.Box.Width(tb.MaxWidth)
	}

	return tb.Styles.Box.Render(finalContent)
}

// Message styles
var (
	UserMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#87CEEB")).
				Bold(true).
				MarginTop(1)

	AssistantMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#90EE90")).
				MarginTop(1)

	SystemMessageStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFA500")).
				Italic(true)
)

// UserMessage renders a user message
func UserMessage(content string, maxWidth int) string {
	prefix := "❯ "
	if maxWidth > 0 {
		content = wrapText(content, maxWidth-4)
	}
	return UserMessageStyle.Render(prefix + content)
}

// AssistantMessage renders an assistant message
func AssistantMessage(content string, maxWidth int) string {
	prefix := "✦ "
	if maxWidth > 0 {
		content = wrapText(content, maxWidth-4)
	}
	return AssistantMessageStyle.Render(prefix + content)
}

// SystemMessage renders a system message
func SystemMessage(content string, maxWidth int) string {
	if maxWidth > 0 {
		content = wrapText(content, maxWidth-4)
	}
	return SystemMessageStyle.Render("⚙ " + content)
}

// StatusBox renders a status display
type StatusBox struct {
	Model      string
	Provider   string
	Workspace  string
	Turns      int
	ToolCalls  int
	Tokens     int
	MaxWidth   int
}

// Render renders the status box
func (sb *StatusBox) Render() string {
	styles := &ToolBoxStyles{
		Box: lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(lipgloss.Color("#7D56F4")).
			Padding(0, 1).
			Margin(1, 0),
		ToolName: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#00D9FF")),
	}

	var content strings.Builder
	content.WriteString(fmt.Sprintf("Model:      %s (%s)\n", sb.Model, sb.Provider))
	content.WriteString(fmt.Sprintf("Workspace:  %s\n", shortenPath(sb.Workspace, 40)))
	content.WriteString(fmt.Sprintf("Turns:      %d\n", sb.Turns))
	content.WriteString(fmt.Sprintf("Tools:      %d\n", sb.ToolCalls))
	content.WriteString(fmt.Sprintf("Tokens:     %d", sb.Tokens))

	if sb.MaxWidth > 0 {
		styles.Box = styles.Box.Width(sb.MaxWidth)
	}

	return styles.Box.Render(content.String())
}

// LoadingBox renders a loading indicator
type LoadingBox struct {
	State      string
	Details    string
	Elapsed    int
	MaxWidth   int
}

// Render renders the loading box
func (lb *LoadingBox) Render() string {
	spinners := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinner := spinners[lb.Elapsed%len(spinners)]

	phrases := getLoadingPhrases(lb.State)
	phrase := phrases[lb.Elapsed%len(phrases)]

	var content string
	if lb.Details != "" {
		content = fmt.Sprintf("%s %s\n   Working on: %s", spinner, phrase, lb.Details)
	} else {
		content = fmt.Sprintf("%s %s", spinner, phrase)
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#FFA500")).
		Padding(0, 1).
		Margin(1, 0)

	if lb.MaxWidth > 0 {
		box = box.Width(lb.MaxWidth)
	}

	return box.Render(content)
}

func getLoadingPhrases(state string) []string {
	phrases := map[string][]string{
		"thinking": {
			"Analyzing request...",
			"Planning approach...",
			"Consulting the codebase...",
			"Generating solution...",
		},
		"reading": {
			"Reading file contents...",
			"Parsing code structure...",
			"Analyzing dependencies...",
		},
		"writing": {
			"Creating new file...",
			"Writing code...",
			"Saving changes...",
		},
		"editing": {
			"Applying edits...",
			"Updating code...",
			"Refactoring...",
		},
		"shell": {
			"Executing command...",
			"Running process...",
			"Waiting for output...",
		},
		"searching": {
			"Searching files...",
			"Finding matches...",
			"Indexing results...",
		},
	}

	if phrases, ok := phrases[state]; ok {
		return phrases
	}
	return phrases["thinking"]
}

// Helper functions

func wrapText(text string, maxWidth int) string {
	if maxWidth <= 0 || len(text) <= maxWidth {
		return text
	}

	var result strings.Builder
	words := strings.Fields(text)
	currentLine := ""

	for _, word := range words {
		if len(currentLine)+len(word)+1 > maxWidth {
			result.WriteString(currentLine)
			result.WriteString("\n")
			currentLine = word
		} else {
			if currentLine != "" {
				currentLine += " "
			}
			currentLine += word
		}
	}

	if currentLine != "" {
		result.WriteString(currentLine)
	}

	return result.String()
}

func shortenPath(path string, maxLength int) string {
	if len(path) <= maxLength {
		return path
	}
	return path[:maxLength-3] + "..."
}
