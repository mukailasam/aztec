// Package components provides reusable TUI components.
package components

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Command represents a command in the palette
type Command struct {
	Name        string
	Description string
	Keys        string
	Category    string
	Handler     func() tea.Cmd
}

// CommandPaletteModel represents the command palette state
type CommandPaletteModel struct {
	commands      []Command
	filtered      []Command
	filter        string
	cursor        int
	width         int
	height        int
	visible       bool
	showCategories bool
}

// CommandPaletteMsg represents messages from the command palette
type CommandPaletteMsg struct {
	Selected *Command
	Cancelled bool
}

// NewCommandPalette creates a new command palette
func NewCommandPalette(commands []Command) *CommandPaletteModel {
	return &CommandPaletteModel{
		commands: commands,
		filtered: commands,
		width:    80,
		height:   20,
	}
}

// Init initializes the command palette
func (m *CommandPaletteModel) Init() tea.Cmd {
	return nil
}

// Update handles messages
func (m *CommandPaletteModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+p", "ctrl+shift+p":
			if !m.visible {
				m.visible = true
				m.filter = ""
				m.cursor = 0
				m.filtered = m.commands
			} else {
				m.visible = false
			}
			return m, nil

		case "esc", "ctrl+c":
			if m.visible {
				m.visible = false
				return m, func() tea.Msg {
					return CommandPaletteMsg{Cancelled: true}
				}
			}
			return m, nil

		case "enter":
			if m.visible && len(m.filtered) > 0 {
				cmd := m.filtered[m.cursor]
				m.visible = false
				return m, func() tea.Msg {
					return CommandPaletteMsg{Selected: &cmd}
				}
			}
			return m, nil

		case "up", "k":
			if m.visible {
				m.cursor--
				if m.cursor < 0 {
					m.cursor = len(m.filtered) - 1
				}
			}
			return m, nil

		case "down", "j":
			if m.visible {
				m.cursor++
				if m.cursor >= len(m.filtered) {
					m.cursor = 0
				}
			}
			return m, nil

		case "backspace":
			if m.visible && len(m.filter) > 0 {
				m.filter = m.filter[:len(m.filter)-1]
				m.filtered = m.filterCommands(m.filter)
				m.cursor = 0
			}
			return m, nil

		default:
			if m.visible && len(msg.String()) == 1 && msg.String() >= " " && msg.String() <= "~" {
				m.filter += msg.String()
				m.filtered = m.filterCommands(m.filter)
				m.cursor = 0
				return m, nil
			}
		}
	}

	return m, nil
}

// View renders the command palette
func (m *CommandPaletteModel) View() string {
	if !m.visible {
		return ""
	}

	var sb strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#7D56F4")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 2).
		Width(m.width)

	sb.WriteString(headerStyle.Render(fmt.Sprintf(" Command Palette (%d commands)", len(m.filtered))))
	sb.WriteString("\n")

	// Filter input
	filterStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#2D2D2D")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 2).
		Width(m.width)

	sb.WriteString(filterStyle.Render("> " + m.filter + "_"))
	sb.WriteString("\n")

	// Commands list
	maxItems := m.height - 4
	start := 0
	if m.cursor >= maxItems {
		start = m.cursor - maxItems + 1
	}
	end := start + maxItems
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	for i := start; i < end; i++ {
		cmd := m.filtered[i]
		isSelected := i == m.cursor

		lineStyle := lipgloss.NewStyle().Padding(0, 2)
		if isSelected {
			lineStyle = lineStyle.
				Background(lipgloss.Color("#444444")).
				Foreground(lipgloss.Color("#FFFFFF"))
		} else {
			lineStyle = lineStyle.Foreground(lipgloss.Color("#AAAAAA"))
		}

		line := fmt.Sprintf("%-20s %s", cmd.Name, cmd.Description)
		if cmd.Keys != "" {
			line += fmt.Sprintf(" [%s]", cmd.Keys)
		}

		sb.WriteString(lineStyle.Render(line))
		sb.WriteString("\n")
	}

	if len(m.filtered) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666")).
			Padding(0, 2).
			Width(m.width)
		sb.WriteString(emptyStyle.Render("No commands found"))
	}

	return sb.String()
}

// filterCommands filters commands based on the filter string
func (m *CommandPaletteModel) filterCommands(filter string) []Command {
	if filter == "" {
		return m.commands
	}

	filtered := make([]Command, 0)
	filterLower := strings.ToLower(filter)

	for _, cmd := range m.commands {
		if strings.Contains(strings.ToLower(cmd.Name), filterLower) ||
		   strings.Contains(strings.ToLower(cmd.Description), filterLower) ||
		   strings.Contains(strings.ToLower(cmd.Category), filterLower) {
			filtered = append(filtered, cmd)
		}
	}

	return filtered
}

// IsVisible returns whether the palette is visible
func (m *CommandPaletteModel) IsVisible() bool {
	return m.visible
}

// SetCommands sets the available commands
func (m *CommandPaletteModel) SetCommands(commands []Command) {
	m.commands = commands
	m.filtered = commands
}

// GetDefaultCommands returns the default set of commands
func GetDefaultCommands() []Command {
	return []Command{
		{
			Name:        "help",
			Description: "Show keyboard shortcuts help",
			Keys:        "/?",
			Category:    "Help",
		},
		{
			Name:        "clear",
			Description: "Clear the screen",
			Keys:        "/clear",
			Category:    "View",
		},
		{
			Name:        "theme",
			Description: "Change color theme",
			Keys:        "/theme",
			Category:    "Settings",
		},
		{
			Name:        "sessions",
			Description: "List saved sessions",
			Keys:        "/sessions",
			Category:    "Sessions",
		},
		{
			Name:        "resume",
			Description: "Resume a previous session",
			Keys:        "/resume <id>",
			Category:    "Sessions",
		},
		{
			Name:        "export",
			Description: "Export session to markdown",
			Keys:        "/export",
			Category:    "Sessions",
		},
		{
			Name:        "approval",
			Description: "Change approval mode",
			Keys:        "/approval",
			Category:    "Settings",
		},
		{
			Name:        "quit",
			Description: "Exit Aztec",
			Keys:        "/quit, Ctrl+C",
			Category:    "Application",
		},
	}
}
