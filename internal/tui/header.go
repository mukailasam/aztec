package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const Version = "3.0.0"

const asciiLogo = ""

var (
	logoStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7D56F4")).Bold(true)
	versionStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF"))
	infoLabelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#AAAAAA"))
	modelStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#00FF00"))
	workspaceStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFA500"))
	separatorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#444444"))
	tipStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")).Italic(true)
)

func RenderHeader(model, provider, workspace string, width int) string {
	var b strings.Builder
	b.WriteString(versionStyle.Render(fmt.Sprintf("Aztec v%s", Version)))
	b.WriteString("\n")
	b.WriteString(infoLabelStyle.Render("Model: ") + modelStyle.Render(model))
	b.WriteString("\n")
	b.WriteString(infoLabelStyle.Render("Provider: ") + workspaceStyle.Render(provider))
	b.WriteString("\n")
	b.WriteString(infoLabelStyle.Render("Workspace: ") + workspaceStyle.Render(shortenPath(workspace, 50)))
	b.WriteString("\n")
	return b.String()
}

func RenderInputPrompt(input string, cursorPos int, placeholder string, width int) string {
	if input == "" {
		return tipStyle.Render(placeholder)
	}
	return input
}

func RenderFooter(showShortcuts bool) string {
	if showShortcuts {
		return "Keyboard shortcuts available"
	}
	return tipStyle.Render("Tips: Type @ to reference files | Tab autocompletes | /sessions, /export, /help")
}

func RenderSeparator(width int) string {
	return separatorStyle.Render(strings.Repeat("-", width))
}

func RenderLoadingIndicator(thought string, elapsed int) string {
	spinners := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinner := spinners[elapsed%len(spinners)]
	return fmt.Sprintf("  %s Thinking...", spinner)
}

func RenderToolExecution(toolName, path, status string) string {
	var icon string
	switch toolName {
	case "READ_FILE":
		icon = "📖"
	case "WRITE_FILE":
		icon = "✎"
	case "EDIT":
		icon = "✏️"
	case "TERMINAL":
		icon = "⚡"
	default:
		icon = "🔧"
	}
	return fmt.Sprintf("%s %s %s", icon, toolName, path)
}

func shortenPath(path string, maxLength int) string {
	if len(path) <= maxLength {
		return path
	}
	return path[:maxLength-3] + "..."
}
