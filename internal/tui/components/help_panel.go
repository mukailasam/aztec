// Package components provides reusable TUI components.
package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// HelpPanelModel represents the keyboard shortcuts help panel
type HelpPanelModel struct {
	width   int
	height  int
	visible bool
}

// Shortcut represents a keyboard shortcut
type Shortcut struct {
	Key         string
	Description string
	Category    string
}

// NewHelpPanel creates a new help panel
func NewHelpPanel() *HelpPanelModel {
	return &HelpPanelModel{
		width:  80,
		height: 30,
	}
}

// Init initializes the help panel
func (m *HelpPanelModel) Init() error {
	return nil
}

// SetVisible sets the visibility of the help panel
func (m *HelpPanelModel) SetVisible(visible bool) {
	m.visible = visible
}

// IsVisible returns whether the help panel is visible
func (m *HelpPanelModel) IsVisible() bool {
	return m.visible
}

// Toggle toggles the visibility of the help panel
func (m *HelpPanelModel) Toggle() {
	m.visible = !m.visible
}

// View renders the help panel
func (m *HelpPanelModel) View() string {
	if !m.visible {
		return ""
	}

	var sb strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#7D56F4")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 2).
		Bold(true).
		Width(m.width)

	sb.WriteString(headerStyle.Render(" ⌨️  Keyboard Shortcuts "))
	sb.WriteString("\n\n")

	// Group shortcuts by category
	categories := m.getShortcutsByCategory()

	categoryStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#7D56F4")).
		Bold(true)

	keyStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFCC66")).
		Bold(true).
		Padding(0, 1)

	descStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#AAAAAA"))

	for category, shortcuts := range categories {
		sb.WriteString(categoryStyle.Render(fmt.Sprintf("┌─ %s ", category)))
		sb.WriteString(categoryStyle.Render(strings.Repeat("─", m.width-len(category)-4)))
		sb.WriteString("\n")

		for _, shortcut := range shortcuts {
			key := keyStyle.Render(shortcut.Key)
			desc := descStyle.Render(shortcut.Description)
			line := fmt.Sprintf("│ %s  %s", key, desc)
			
			// Pad line to width
			padding := m.width - lipgloss.Width(line) - 2
			if padding > 0 {
				line += strings.Repeat(" ", padding) + " │"
			}
			
			sb.WriteString(line)
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}

	// Footer
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666666")).
		Padding(0, 2).
		Width(m.width)

	sb.WriteString(footerStyle.Render(" Press ? or F1 to close this help "))

	return sb.String()
}

// getShortcutsByCategory returns shortcuts grouped by category
func (m *HelpPanelModel) getShortcutsByCategory() map[string][]Shortcut {
	return map[string][]Shortcut{
		"Navigation": {
			{Key: "↑/k", Description: "Move up in suggestions"},
			{Key: "↓/j", Description: "Move down in suggestions"},
			{Key: "→", Description: "Drill into directory"},
			{Key: "←", Description: "Go to parent directory"},
			{Key: "Tab", Description: "Autocomplete selected suggestion"},
			{Key: "Enter", Description: "Submit message"},
		},
		"File Search": {
			{Key: "@", Description: "Trigger file autocomplete"},
			{Key: "Esc", Description: "Close file search"},
		},
		"Commands": {
			{Key: "Ctrl+P", Description: "Open command palette"},
			{Key: "/?", Description: "Show this help panel"},
			{Key: "/clear", Description: "Clear the screen"},
			{Key: "/theme", Description: "Change color theme"},
			{Key: "/sessions", Description: "List saved sessions"},
		},
		"Application": {
			{Key: "Ctrl+C", Description: "Quit Aztec"},
			{Key: "Ctrl+L", Description: "Focus input"},
			{Key: "Ctrl+R", Description: "Retry last command"},
		},
		"Tool Execution": {
			{Key: "Y", Description: "Confirm tool execution"},
			{Key: "N", Description: "Decline tool execution"},
			{Key: "A", Description: "Allow all (YOLO mode)"},
		},
	}
}

// SetSize sets the panel dimensions
func (m *HelpPanelModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// GetShortcuts returns all shortcuts as a flat list
func (m *HelpPanelModel) GetShortcuts() []Shortcut {
	allShortcuts := make([]Shortcut, 0)
	for _, shortcuts := range m.getShortcutsByCategory() {
		allShortcuts = append(allShortcuts, shortcuts...)
	}
	return allShortcuts
}
