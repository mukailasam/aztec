package tui

import "github.com/charmbracelet/lipgloss"

// Colors represents terminal color scheme
type Colors struct {
	Reset   string
	Bold    string
	Dim     string
	Red     string
	Green   string
	Yellow  string
	Blue    string
	Magenta string
	Cyan    string
	White   string
}

// DefaultColors returns the default color scheme
func DefaultColors() *Colors {
	return &Colors{
		Reset:   "\033[0m",
		Bold:    "\033[1m",
		Dim:     "\033[2m",
		Red:     "\033[31m",
		Green:   "\033[32m",
		Yellow:  "\033[33m",
		Blue:    "\033[34m",
		Magenta: "\033[35m",
		Cyan:    "\033[36m",
		White:   "\033[37m",
	}
}

// NoColors returns a color scheme with no colors
func NoColors() *Colors {
	return &Colors{
		Reset: "", Bold: "", Dim: "",
		Red: "", Green: "", Yellow: "", Blue: "", Magenta: "", Cyan: "", White: "",
	}
}

// Theme represents the application theme
type Theme struct {
	Primary   lipgloss.Color
	Secondary lipgloss.Color
	Success   lipgloss.Color
	Error     lipgloss.Color
	Warning   lipgloss.Color
	Info      lipgloss.Color
}

// DefaultTheme returns the default theme
func DefaultTheme() *Theme {
	return &Theme{
		Primary:   lipgloss.Color("#7D56F4"),
		Secondary: lipgloss.Color("#E0E0E0"),
		Success:   lipgloss.Color("#00FF00"),
		Error:     lipgloss.Color("#FF5555"),
		Warning:   lipgloss.Color("#FFFF55"),
		Info:      lipgloss.Color("#55FFFF"),
	}
}
