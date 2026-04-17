// Package theme provides theming support for the TUI.
// Supports multiple built-in themes and custom theme creation.
package theme

import (
	"github.com/charmbracelet/lipgloss"
)

// ColorScheme defines a complete color palette
type ColorScheme struct {
	// Primary colors
	Primary       lipgloss.Color
	PrimaryDark   lipgloss.Color
	PrimaryLight  lipgloss.Color

	// Secondary colors
	Secondary     lipgloss.Color
	SecondaryDark lipgloss.Color
	SecondaryLight lipgloss.Color

	// Semantic colors
	Success       lipgloss.Color
	Warning       lipgloss.Color
	Error         lipgloss.Color
	Info          lipgloss.Color

	// Text colors
	TextPrimary   lipgloss.Color
	TextSecondary lipgloss.Color
	TextMuted     lipgloss.Color
	TextInverse   lipgloss.Color

	// Background colors
	Background    lipgloss.Color
	Surface       lipgloss.Color
	Border        lipgloss.Color
	Highlight     lipgloss.Color

	// Syntax highlighting
	Keyword       lipgloss.Color
	String        lipgloss.Color
	Number        lipgloss.Color
	Comment       lipgloss.Color
	Function      lipgloss.Color
	Type          lipgloss.Color
}

// Theme defines a complete UI theme
type Theme struct {
	Name        string
	Description string
	Colors      ColorScheme
	Border      lipgloss.Border
}

// ThemeManager manages theme loading and switching
type ThemeManager struct {
	themes      map[string]*Theme
	currentTheme *Theme
}

// NewThemeManager creates a new theme manager
func NewThemeManager() *ThemeManager {
	m := &ThemeManager{
		themes: make(map[string]*Theme),
	}

	// Register built-in themes
	m.registerBuiltInThemes()

	return m
}

// registerBuiltInThemes registers all built-in themes
func (m *ThemeManager) registerBuiltInThemes() {
	m.RegisterTheme(DefaultDarkTheme())
	m.RegisterTheme(DefaultLightTheme())
	m.RegisterTheme(DraculaTheme())
	m.RegisterTheme(GitHubDarkTheme())
	m.RegisterTheme(GitHubLightTheme())
	m.RegisterTheme(AyuTheme())
	m.RegisterTheme(MonokaiTheme())
}

// RegisterTheme adds a theme to the manager
func (m *ThemeManager) RegisterTheme(theme *Theme) {
	m.themes[theme.Name] = theme
}

// GetTheme returns a theme by name
func (m *ThemeManager) GetTheme(name string) (*Theme, bool) {
	theme, ok := m.themes[name]
	return theme, ok
}

// SetTheme sets the current theme
func (m *ThemeManager) SetTheme(name string) error {
	theme, ok := m.themes[name]
	if !ok {
		return ErrThemeNotFound{name: name}
	}
	m.currentTheme = theme
	return nil
}

// GetCurrentTheme returns the current theme
func (m *ThemeManager) GetCurrentTheme() *Theme {
	if m.currentTheme == nil {
		return m.themes["default-dark"]
	}
	return m.currentTheme
}

// ListThemes returns all available theme names
func (m *ThemeManager) ListThemes() []string {
	names := make([]string, 0, len(m.themes))
	for name := range m.themes {
		names = append(names, name)
	}
	return names
}

// ErrThemeNotFound is returned when a theme is not found
type ErrThemeNotFound struct {
	name string
}

func (e ErrThemeNotFound) Error() string {
	return "theme not found: " + e.name
}

// Built-in Themes

// DefaultDarkTheme returns the default dark theme
func DefaultDarkTheme() *Theme {
	return &Theme{
		Name:        "default-dark",
		Description: "Default dark theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#7D56F4"),
			PrimaryDark:   lipgloss.Color("#5B3FC4"),
			PrimaryLight:  lipgloss.Color("#9D7BF8"),
			Secondary:     lipgloss.Color("#E0E0E0"),
			SecondaryDark: lipgloss.Color("#B0B0B0"),
			SecondaryLight: lipgloss.Color("#FFFFFF"),
			Success:       lipgloss.Color("#00FF00"),
			Warning:       lipgloss.Color("#FFFF00"),
			Error:         lipgloss.Color("#FF5555"),
			Info:          lipgloss.Color("#55FFFF"),
			TextPrimary:   lipgloss.Color("#FFFFFF"),
			TextSecondary: lipgloss.Color("#AAAAAA"),
			TextMuted:     lipgloss.Color("#666666"),
			TextInverse:   lipgloss.Color("#000000"),
			Background:    lipgloss.Color("#1E1E1E"),
			Surface:       lipgloss.Color("#2D2D2D"),
			Border:        lipgloss.Color("#444444"),
			Highlight:     lipgloss.Color("#00D9FF"),
			Keyword:       lipgloss.Color("#FF79C6"),
			String:        lipgloss.Color("#F1FA8C"),
			Number:        lipgloss.Color("#BD93F9"),
			Comment:       lipgloss.Color("#6272A4"),
			Function:      lipgloss.Color("#50FA7B"),
			Type:          lipgloss.Color("#8BE9FD"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// DefaultLightTheme returns the default light theme
func DefaultLightTheme() *Theme {
	return &Theme{
		Name:        "default-light",
		Description: "Default light theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#5B3FC4"),
			PrimaryDark:   lipgloss.Color("#4A2FA0"),
			PrimaryLight:  lipgloss.Color("#7D56F4"),
			Secondary:     lipgloss.Color("#404040"),
			SecondaryDark: lipgloss.Color("#202020"),
			SecondaryLight: lipgloss.Color("#606060"),
			Success:       lipgloss.Color("#00AA00"),
			Warning:       lipgloss.Color("#AAAA00"),
			Error:         lipgloss.Color("#DD4444"),
			Info:          lipgloss.Color("#00AAAA"),
			TextPrimary:   lipgloss.Color("#202020"),
			TextSecondary: lipgloss.Color("#606060"),
			TextMuted:     lipgloss.Color("#909090"),
			TextInverse:   lipgloss.Color("#FFFFFF"),
			Background:    lipgloss.Color("#FFFFFF"),
			Surface:       lipgloss.Color("#F5F5F5"),
			Border:        lipgloss.Color("#DDDDDD"),
			Highlight:     lipgloss.Color("#0088AA"),
			Keyword:       lipgloss.Color("#A626A4"),
			String:        lipgloss.Color("#50A14F"),
			Number:        lipgloss.Color("#986801"),
			Comment:       lipgloss.Color("#A0A1A7"),
			Function:      lipgloss.Color("#4078F2"),
			Type:          lipgloss.Color("#E45649"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// DraculaTheme returns the Dracula theme
func DraculaTheme() *Theme {
	return &Theme{
		Name:        "dracula",
		Description: "Dracula theme (draculatheme.com)",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#BD93F9"),
			PrimaryDark:   lipgloss.Color("#8B6BC9"),
			PrimaryLight:  lipgloss.Color("#D4B4FC"),
			Secondary:     lipgloss.Color("#F8F8F2"),
			SecondaryDark: lipgloss.Color("#BFBFB9"),
			SecondaryLight: lipgloss.Color("#FFFFFF"),
			Success:       lipgloss.Color("#50FA7B"),
			Warning:       lipgloss.Color("#F1FA8C"),
			Error:         lipgloss.Color("#FF5555"),
			Info:          lipgloss.Color("#8BE9FD"),
			TextPrimary:   lipgloss.Color("#F8F8F2"),
			TextSecondary: lipgloss.Color("#BFBFB9"),
			TextMuted:     lipgloss.Color("#6272A4"),
			TextInverse:   lipgloss.Color("#282A36"),
			Background:    lipgloss.Color("#282A36"),
			Surface:       lipgloss.Color("#44475A"),
			Border:        lipgloss.Color("#6272A4"),
			Highlight:     lipgloss.Color("#FF79C6"),
			Keyword:       lipgloss.Color("#FF79C6"),
			String:        lipgloss.Color("#F1FA8C"),
			Number:        lipgloss.Color("#BD93F9"),
			Comment:       lipgloss.Color("#6272A4"),
			Function:      lipgloss.Color("#50FA7B"),
			Type:          lipgloss.Color("#8BE9FD"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// GitHubDarkTheme returns the GitHub Dark theme
func GitHubDarkTheme() *Theme {
	return &Theme{
		Name:        "github-dark",
		Description: "GitHub Dark theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#58A6FF"),
			PrimaryDark:   lipgloss.Color("#1F6FEB"),
			PrimaryLight:  lipgloss.Color("#79C0FF"),
			Secondary:     lipgloss.Color("#C9D1D9"),
			SecondaryDark: lipgloss.Color("#8B949E"),
			SecondaryLight: lipgloss.Color("#F0F6FC"),
			Success:       lipgloss.Color("#3FB950"),
			Warning:       lipgloss.Color("#D29922"),
			Error:         lipgloss.Color("#F85149"),
			Info:          lipgloss.Color("#58A6FF"),
			TextPrimary:   lipgloss.Color("#C9D1D9"),
			TextSecondary: lipgloss.Color("#8B949E"),
			TextMuted:     lipgloss.Color("#484F58"),
			TextInverse:   lipgloss.Color("#0D1117"),
			Background:    lipgloss.Color("#0D1117"),
			Surface:       lipgloss.Color("#161B22"),
			Border:        lipgloss.Color("#30363D"),
			Highlight:     lipgloss.Color("#1F6FEB"),
			Keyword:       lipgloss.Color("#FF7B72"),
			String:        lipgloss.Color("#A5D6FF"),
			Number:        lipgloss.Color("#79C0FF"),
			Comment:       lipgloss.Color("#8B949E"),
			Function:      lipgloss.Color("#D2A8FF"),
			Type:          lipgloss.Color("#FFA657"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// GitHubLightTheme returns the GitHub Light theme
func GitHubLightTheme() *Theme {
	return &Theme{
		Name:        "github-light",
		Description: "GitHub Light theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#0969DA"),
			PrimaryDark:   lipgloss.Color("#0550AE"),
			PrimaryLight:  lipgloss.Color("#58A6FF"),
			Secondary:     lipgloss.Color("#24292F"),
			SecondaryDark: lipgloss.Color("#57606A"),
			SecondaryLight: lipgloss.Color("#6E7781"),
			Success:       lipgloss.Color("#1A7F37"),
			Warning:       lipgloss.Color("#9A6700"),
			Error:         lipgloss.Color("#D1242F"),
			Info:          lipgloss.Color("#0969DA"),
			TextPrimary:   lipgloss.Color("#24292F"),
			TextSecondary: lipgloss.Color("#57606A"),
			TextMuted:     lipgloss.Color("#8C959F"),
			TextInverse:   lipgloss.Color("#FFFFFF"),
			Background:    lipgloss.Color("#FFFFFF"),
			Surface:       lipgloss.Color("#F6F8FA"),
			Border:        lipgloss.Color("#D0D7DE"),
			Highlight:     lipgloss.Color("#0969DA"),
			Keyword:       lipgloss.Color("#CF222E"),
			String:        lipgloss.Color("#0A3069"),
			Number:        lipgloss.Color("#0550AE"),
			Comment:       lipgloss.Color("#6E7781"),
			Function:      lipgloss.Color("#8250DF"),
			Type:          lipgloss.Color("#953800"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// AyuTheme returns the Ayu Dark theme
func AyuTheme() *Theme {
	return &Theme{
		Name:        "ayu",
		Description: "Ayu Dark theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#FFCC66"),
			PrimaryDark:   lipgloss.Color("#E6B340"),
			PrimaryLight:  lipgloss.Color("#FFE099"),
			Secondary:     lipgloss.Color("#E6E1CF"),
			SecondaryDark: lipgloss.Color("#B8B29A"),
			SecondaryLight: lipgloss.Color("#FFFFFF"),
			Success:       lipgloss.Color("#B8CC52"),
			Warning:       lipgloss.Color("#FFCC66"),
			Error:         lipgloss.Color("#FF3333"),
			Info:          lipgloss.Color("#36A3D9"),
			TextPrimary:   lipgloss.Color("#E6E1CF"),
			TextSecondary: lipgloss.Color("#B8B29A"),
			TextMuted:     lipgloss.Color("#5C6773"),
			TextInverse:   lipgloss.Color("#0F1419"),
			Background:    lipgloss.Color("#0F1419"),
			Surface:       lipgloss.Color("#191F26"),
			Border:        lipgloss.Color("#5C6773"),
			Highlight:     lipgloss.Color("#FFCC66"),
			Keyword:       lipgloss.Color("#FF7733"),
			String:        lipgloss.Color("#B8CC52"),
			Number:        lipgloss.Color("#FFCC66"),
			Comment:       lipgloss.Color("#5C6773"),
			Function:      lipgloss.Color("#36A3D9"),
			Type:          lipgloss.Color("#FFEE99"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// MonokaiTheme returns the Monokai theme
func MonokaiTheme() *Theme {
	return &Theme{
		Name:        "monokai",
		Description: "Monokai theme",
		Colors: ColorScheme{
			Primary:       lipgloss.Color("#A6E22E"),
			PrimaryDark:   lipgloss.Color("#8BC31E"),
			PrimaryLight:  lipgloss.Color("#C1F54E"),
			Secondary:     lipgloss.Color("#F8F8F2"),
			SecondaryDark: lipgloss.Color("#B0B0A8"),
			SecondaryLight: lipgloss.Color("#FFFFFF"),
			Success:       lipgloss.Color("#A6E22E"),
			Warning:       lipgloss.Color("#E6DB74"),
			Error:         lipgloss.Color("#F92672"),
			Info:          lipgloss.Color("#66D9EF"),
			TextPrimary:   lipgloss.Color("#F8F8F2"),
			TextSecondary: lipgloss.Color("#B0B0A8"),
			TextMuted:     lipgloss.Color("#75715E"),
			TextInverse:   lipgloss.Color("#272822"),
			Background:    lipgloss.Color("#272822"),
			Surface:       lipgloss.Color("#3E3D32"),
			Border:        lipgloss.Color("#75715E"),
			Highlight:     lipgloss.Color("#F92672"),
			Keyword:       lipgloss.Color("#F92672"),
			String:        lipgloss.Color("#E6DB74"),
			Number:        lipgloss.Color("#AE81FF"),
			Comment:       lipgloss.Color("#75715E"),
			Function:      lipgloss.Color("#A6E22E"),
			Type:          lipgloss.Color("#66D9EF"),
		},
		Border: lipgloss.RoundedBorder(),
	}
}

// Style builders

// NewPrimaryStyle creates a primary colored style
func (t *Theme) NewPrimaryStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Primary)
}

// NewSuccessStyle creates a success colored style
func (t *Theme) NewSuccessStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Success)
}

// NewErrorStyle creates an error colored style
func (t *Theme) NewErrorStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Error)
}

// NewWarningStyle creates a warning colored style
func (t *Theme) NewWarningStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Warning)
}

// NewInfoStyle creates an info colored style
func (t *Theme) NewInfoStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Info)
}

// NewMutedStyle creates a muted text style
func (t *Theme) NewMutedStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.TextMuted)
}

// NewBorderStyle creates a border style
func (t *Theme) NewBorderStyle() lipgloss.Style {
	return lipgloss.NewStyle().Border(t.Border).BorderForeground(t.Colors.Border)
}

// NewSurfaceStyle creates a surface background style
func (t *Theme) NewSurfaceStyle() lipgloss.Style {
	return lipgloss.NewStyle().Background(t.Colors.Surface)
}

// NewHighlightStyle creates a highlight style
func (t *Theme) NewHighlightStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(t.Colors.Highlight).Bold(true)
}
