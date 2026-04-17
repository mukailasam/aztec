// Package components provides reusable TUI components for session management.
package components

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/user/aztec/internal/session"
)

// SessionBrowserModel represents a session browser/list view
type SessionBrowserModel struct {
	width       int
	height      int
	sessions    []session.SessionInfo
	cursor      int
	scrollOffset int
	visible     bool
	selected    *session.SessionInfo
	filter      string
	sortBy      string // "date", "turns", "name"
}

// SessionBrowserMsg represents a message from the session browser
type SessionBrowserMsg struct {
	Selected *session.SessionInfo
	Action   string // "select", "delete", "export", "cancel"
}

// NewSessionBrowser creates a new session browser
func NewSessionBrowser() *SessionBrowserModel {
	return &SessionBrowserModel{
		width:  80,
		height: 20,
		sortBy: "date",
	}
}

// Init initializes the session browser
func (m *SessionBrowserModel) Init() error {
	return nil
}

// SetSessions sets the sessions to display
func (m *SessionBrowserModel) SetSessions(sessions []session.SessionInfo) {
	m.sessions = sessions
	m.sortSessions()
}

// SetVisible sets the visibility of the session browser
func (m *SessionBrowserModel) SetVisible(visible bool) {
	m.visible = visible
}

// IsVisible returns whether the session browser is visible
func (m *SessionBrowserModel) IsVisible() bool {
	return m.visible
}

// Update handles messages
func (m *SessionBrowserModel) Update(msg interface{}) (interface{}, func() interface{}) {
	// This would be implemented with tea.Msg in the actual TUI
	return m, nil
}

// View renders the session browser
func (m *SessionBrowserModel) View() string {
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

	sb.WriteString(headerStyle.Render(fmt.Sprintf(" 📁 Sessions (%d total) ", len(m.sessions))))
	sb.WriteString("\n\n")

	// Column headers
	headerRowStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#7D56F4")).
		Bold(true).
		Padding(0, 1)

	col1 := fmt.Sprintf("%-12s", "ID")
	col2 := fmt.Sprintf("%-10s", "Turns")
	col3 := fmt.Sprintf("%-10s", "Tokens")
	col4 := fmt.Sprintf("%-20s", "Workspace")
	col5 := fmt.Sprintf("%-15s", "Date")

	headerRow := fmt.Sprintf("%s %s %s %s %s", col1, col2, col3, col4, col5)
	sb.WriteString(headerRowStyle.Render(headerRow))
	sb.WriteString("\n")
	sb.WriteString(strings.Repeat("─", m.width))
	sb.WriteString("\n")

	// Sessions list
	maxItems := m.height - 8
	start := m.scrollOffset
	end := start + maxItems
	if end > len(m.sessions) {
		end = len(m.sessions)
	}

	for i := start; i < end; i++ {
		sess := m.sessions[i]
		isSelected := i == m.cursor

		rowStyle := lipgloss.NewStyle().Padding(0, 1)
		if isSelected {
			rowStyle = rowStyle.
				Background(lipgloss.Color("#444444")).
				Foreground(lipgloss.Color("#FFFFFF"))
		} else {
			rowStyle = rowStyle.Foreground(lipgloss.Color("#AAAAAA"))
		}

		idShort := sess.ID
		if len(idShort) > 10 {
			idShort = idShort[:8] + ".."
		}

		workspaceShort := sess.Workspace
		if len(workspaceShort) > 20 {
			workspaceShort = "..." + workspaceShort[len(workspaceShort)-17:]
		}

		dateStr := sess.StartTime.Format("2006-01-02")

		row := fmt.Sprintf("%-12s %-10d %-10d %-20s %-15s",
			idShort,
			sess.TurnCount,
			sess.TokenCount,
			workspaceShort,
			dateStr,
		)

		sb.WriteString(rowStyle.Render(row))
		sb.WriteString("\n")
	}

	if len(m.sessions) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#666666")).
			Padding(0, 2).
			Width(m.width)
		sb.WriteString(emptyStyle.Render("No sessions found. Start a new session to see it here."))
	}

	// Footer with instructions
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666666")).
		Padding(0, 2).
		Width(m.width)

	instructions := "↑/↓ Navigate  •  Enter Resume  •  E Export  •  D Delete  •  Esc Close"
	if len(m.sessions) > maxItems {
		instructions += fmt.Sprintf("  •  Scroll %d/%d", start+1, len(m.sessions))
	}

	sb.WriteString(footerStyle.Render(instructions))

	return sb.String()
}

// sortSessions sorts the sessions based on the current sort criteria
func (m *SessionBrowserModel) sortSessions() {
	switch m.sortBy {
	case "date":
		sort.Slice(m.sessions, func(i, j int) bool {
			return m.sessions[i].StartTime.After(m.sessions[j].StartTime)
		})
	case "turns":
		sort.Slice(m.sessions, func(i, j int) bool {
			return m.sessions[i].TurnCount > m.sessions[j].TurnCount
		})
	case "name":
		sort.Slice(m.sessions, func(i, j int) bool {
			return m.sessions[i].Workspace < m.sessions[j].Workspace
		})
	}
}

// SetSize sets the browser dimensions
func (m *SessionBrowserModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// MoveCursor moves the cursor up or down
func (m *SessionBrowserModel) MoveCursor(delta int) {
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.sessions) {
		m.cursor = len(m.sessions) - 1
	}

	// Adjust scroll offset
	maxItems := m.height - 8
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	}
	if m.cursor >= m.scrollOffset+maxItems {
		m.scrollOffset = m.cursor - maxItems + 1
	}
}

// GetSelected returns the currently selected session
func (m *SessionBrowserModel) GetSelected() *session.SessionInfo {
	if len(m.sessions) > 0 && m.cursor >= 0 && m.cursor < len(m.sessions) {
		return &m.sessions[m.cursor]
	}
	return nil
}

// SetFilter sets a filter for sessions
func (m *SessionBrowserModel) SetFilter(filter string) {
	m.filter = filter
	// In a full implementation, this would filter the sessions list
}

// SetSortBy sets the sort criteria
func (m *SessionBrowserModel) SetSortBy(sortBy string) {
	m.sortBy = sortBy
	m.sortSessions()
}

// GetSessionActions returns available actions for a session
func (m *SessionBrowserModel) GetSessionActions() []string {
	return []string{
		"Resume",
		"Export to Markdown",
		"Export to JSONL",
		"Fork Session",
		"Delete",
	}
}

// FormatSessionSummary returns a formatted summary of a session
func FormatSessionSummary(sess *session.SessionInfo) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("Session: %s\n", sess.ID[:8]))
	sb.WriteString(fmt.Sprintf("Workspace: %s\n", sess.Workspace))
	sb.WriteString(fmt.Sprintf("Model: %s (%s)\n", sess.Model, sess.Provider))
	sb.WriteString(fmt.Sprintf("Started: %s\n", sess.StartTime.Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("Turns: %d\n", sess.TurnCount))
	sb.WriteString(fmt.Sprintf("Tokens: %d\n", sess.TokenCount))

	duration := sess.EndTime.Sub(sess.StartTime)
	if duration < time.Hour {
		sb.WriteString(fmt.Sprintf("Duration: %d minutes\n", int(duration.Minutes())))
	} else {
		sb.WriteString(fmt.Sprintf("Duration: %d hours %d minutes\n",
			int(duration.Hours()), int(duration.Minutes())%60))
	}

	return sb.String()
}
