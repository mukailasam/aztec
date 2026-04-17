// Package components provides reusable TUI components.
package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/user/aztec/internal/tools"
)

// DiffViewerModel represents a diff viewer for showing file changes
type DiffViewerModel struct {
	width        int
	height       int
	oldContent   string
	newContent   string
	filename     string
	scrollOffset int
	visible      bool
}

// DiffLine represents a single line in the diff
type DiffLine struct {
	Type    DiffLineType // unchanged, added, removed
	Content string
	LineNum int
}

// DiffLineType represents the type of diff line
type DiffLineType int

const (
	DiffUnchanged DiffLineType = iota
	DiffAdded
	DiffRemoved
)

// NewDiffViewer creates a new diff viewer
func NewDiffViewer() *DiffViewerModel {
	return &DiffViewerModel{
		width:  80,
		height: 20,
	}
}

// Init initializes the diff viewer
func (m *DiffViewerModel) Init() error {
	return nil
}

// SetDiff sets the content to display
func (m *DiffViewerModel) SetDiff(filename, oldContent, newContent string) {
	m.filename = filename
	m.oldContent = oldContent
	m.newContent = newContent
	m.visible = true
	m.scrollOffset = 0
}

// SetVisible sets the visibility of the diff viewer
func (m *DiffViewerModel) SetVisible(visible bool) {
	m.visible = visible
}

// IsVisible returns whether the diff viewer is visible
func (m *DiffViewerModel) IsVisible() bool {
	return m.visible
}

// Scroll scrolls the diff viewer
func (m *DiffViewerModel) Scroll(delta int) {
	m.scrollOffset += delta
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

// View renders the diff viewer
func (m *DiffViewerModel) View() string {
	if !m.visible {
		return ""
	}

	var sb strings.Builder

	// Header
	headerStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#0088AA")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 2).
		Bold(true).
		Width(m.width)

	sb.WriteString(headerStyle.Render(fmt.Sprintf(" 📝 Diff View: %s ", m.filename)))
	sb.WriteString("\n\n")

	// Generate diff lines
	diffLines := m.generateDiffLines()

	// Styles
	addedStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#005500")).
		Foreground(lipgloss.Color("#00FF00"))

	removedStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#550000")).
		Foreground(lipgloss.Color("#FF5555"))

	unchangedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#888888"))

	lineNumStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666666")).
		Width(4).
		Align(lipgloss.Right)

	// Display diff lines
	maxLines := m.height - 4
	start := m.scrollOffset
	end := start + maxLines
	if end > len(diffLines) {
		end = len(diffLines)
	}

	for i := start; i < end; i++ {
		line := diffLines[i]
		lineNum := lineNumStyle.Render(fmt.Sprintf("%3d", line.LineNum))

		var content string
		switch line.Type {
		case DiffAdded:
			content = addedStyle.Render(fmt.Sprintf("+ %s", line.Content))
		case DiffRemoved:
			content = removedStyle.Render(fmt.Sprintf("- %s", line.Content))
		case DiffUnchanged:
			content = unchangedStyle.Render(fmt.Sprintf("  %s", line.Content))
		}

		sb.WriteString(fmt.Sprintf("%s %s", lineNum, content))
		sb.WriteString("\n")
	}

	// Footer with scroll info
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666666")).
		Padding(0, 2).
		Width(m.width)

	scrollInfo := fmt.Sprintf("Lines %d-%d of %d", start+1, end, len(diffLines))
	if len(diffLines) > maxLines {
		scrollInfo += " (Use ↑/↓ to scroll)"
	}

	sb.WriteString(footerStyle.Render(scrollInfo))

	return sb.String()
}

// generateDiffLines generates a simple line-by-line diff
func (m *DiffViewerModel) generateDiffLines() []DiffLine {
	oldLines := strings.Split(m.oldContent, "\n")
	newLines := strings.Split(m.newContent, "\n")

	var diffLines []DiffLine

	// Simple diff: show removed lines from old, then added lines from new
	maxLen := len(oldLines)
	if len(newLines) > maxLen {
		maxLen = len(newLines)
	}

	for i := 0; i < maxLen; i++ {
		var oldLine, newLine string
		if i < len(oldLines) {
			oldLine = oldLines[i]
		}
		if i < len(newLines) {
			newLine = newLines[i]
		}

		if oldLine != newLine {
			if oldLine != "" {
				diffLines = append(diffLines, DiffLine{
					Type:    DiffRemoved,
					Content: oldLine,
					LineNum: i + 1,
				})
			}
			if newLine != "" {
				diffLines = append(diffLines, DiffLine{
					Type:    DiffAdded,
					Content: newLine,
					LineNum: i + 1,
				})
			}
		} else {
			diffLines = append(diffLines, DiffLine{
				Type:    DiffUnchanged,
				Content: oldLine,
				LineNum: i + 1,
			})
		}
	}

	return diffLines
}

// SetSize sets the viewer dimensions
func (m *DiffViewerModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// FromToolResult creates a diff view from a tool result
// Note: This is a placeholder for when ToolResult supports metadata
func (m *DiffViewerModel) FromToolResult(result *tools.ToolResult, filename string) {
	if result == nil {
		return
	}
	// For now, just show the content
	m.SetDiff(filename, "", result.Content)
}

// GetSummary returns a summary of the changes
func (m *DiffViewerModel) GetSummary() string {
	diffLines := m.generateDiffLines()

	added := 0
	removed := 0

	for _, line := range diffLines {
		switch line.Type {
		case DiffAdded:
			added++
		case DiffRemoved:
			removed++
		}
	}

	return fmt.Sprintf("+%d -%d", added, removed)
}
