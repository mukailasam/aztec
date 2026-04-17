package syntax

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
)

// Highlighter provides syntax highlighting for code
type Highlighter struct {
	style *chroma.Style
}

// NewHighlighter creates a new syntax highlighter
func NewHighlighter() *Highlighter {
	// Use a dark theme suitable for terminal
	style := styles.Get("dracula")
	if style == nil {
		style = styles.Fallback
	}
	return &Highlighter{
		style: style,
	}
}

// Highlight highlights code with the detected language
func (h *Highlighter) Highlight(code, language string, width int) string {
	// Get lexer for the language
	lexer := lexers.Get(language)
	if lexer == nil {
		// Try to detect from file extension
		lexer = lexers.Match(language)
	}
	if lexer == nil {
		// Use text lexer as fallback
		lexer = lexers.Analyse(code)
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}

	// Normalize the lexer
	lexer = chroma.Coalesce(lexer)

	// Tokenize the code
	iterator, err := lexer.Tokenise(nil, code)
	if err != nil {
		return code // Return original on error
	}

	// Get the terminal formatter
	formatter := formatters.Get("terminal256")
	if formatter == nil {
		formatter = formatters.Fallback
	}

	// Format the output
	var buf strings.Builder
	err = formatter.Format(&buf, h.style, iterator)
	if err != nil {
		return code // Return original on error
	}

	return buf.String()
}

// HighlightByPath highlights code based on file path
func (h *Highlighter) HighlightByPath(code, path string, width int) string {
	// Extract language from file extension
	language := getLanguageFromPath(path)
	return h.Highlight(code, language, width)
}

// getLanguageFromPath extracts language hint from file path
func getLanguageFromPath(path string) string {
	// Common file extensions
	extMap := map[string]string{
		".go":    "go",
		".py":    "python",
		".js":    "javascript",
		".ts":    "typescript",
		".tsx":   "typescript",
		".jsx":   "javascript",
		".java":  "java",
		".c":     "c",
		".cpp":   "cpp",
		".h":     "c",
		".hpp":   "cpp",
		".cs":    "csharp",
		".rb":    "ruby",
		".rs":    "rust",
		".php":   "php",
		".swift": "swift",
		".kt":    "kotlin",
		".scala": "scala",
		".sh":    "bash",
		".zsh":   "zsh",
		".fish":  "fish",
		".ps1":   "powershell",
		".bat":   "batch",
		".cmd":   "batch",
		".json":  "json",
		".xml":   "xml",
		".yaml":  "yaml",
		".yml":   "yaml",
		".toml":  "toml",
		".ini":   "ini",
		".cfg":   "ini",
		".conf":  "ini",
		".md":    "markdown",
		".html":  "html",
		".htm":   "html",
		".css":   "css",
		".scss":  "scss",
		".sass":  "sass",
		".less":  "less",
		".sql":   "sql",
		".graphql": "graphql",
		".dockerfile": "dockerfile",
		".makefile": "makefile",
		".mod":   "go",
		".sum":   "go",
	}

	// Get extension
	for ext, lang := range extMap {
		if strings.HasSuffix(strings.ToLower(path), ext) {
			return lang
		}
	}

	// Check for special filenames
	lowerPath := strings.ToLower(path)
	if strings.HasSuffix(lowerPath, "dockerfile") {
		return "dockerfile"
	}
	if strings.HasSuffix(lowerPath, "makefile") {
		return "makefile"
	}
	if strings.HasSuffix(lowerPath, "go.mod") || strings.HasSuffix(lowerPath, "go.sum") {
		return "go"
	}

	return ""
}

// GetSupportedLanguages returns a list of supported languages
func GetSupportedLanguages() []string {
	// Common programming languages supported by chroma
	return []string{
		"Go", "Python", "JavaScript", "TypeScript", "Java", "C", "C++", "C#",
		"Ruby", "Rust", "PHP", "Swift", "Kotlin", "Scala", "Shell", "PowerShell",
		"JSON", "XML", "YAML", "TOML", "INI", "Markdown", "HTML", "CSS", "SCSS",
		"SQL", "GraphQL", "Dockerfile", "Makefile",
	}
}
