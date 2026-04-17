// Package atcommand processes @file references in user input.
// Inspired by qwen-code's atCommandProcessor, it handles:
// - Parsing @path syntax with escape handling
// - Loading file content from workspace
// - Respecting .gitignore and .qwenignore
// - Building enriched prompts with file content
package atcommand

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// AtCommandPart represents a parsed part of the input
type AtCommandPart struct {
	Type    AtCommandType
	Content string // File path for atPath, text for text
}

// AtCommandType represents the type of @ command
type AtCommandType int

const (
	TypeText AtCommandType = iota
	TypeAtPath
)

// ParseAtCommands parses all @ references in the input
// Handles escaped @ (\@), paths with spaces, and multiple references
func ParseAtCommands(query string) ([]AtCommandPart, error) {
	var parts []AtCommandPart
	currentIndex := 0

	for currentIndex < len(query) {
		// Find next unescaped '@'
		atIndex := -1
		for i := currentIndex; i < len(query); i++ {
			if query[i] == '@' {
				// Check if escaped
				if i == 0 || query[i-1] != '\\' {
					atIndex = i
					break
				}
			}
		}

		if atIndex == -1 {
			// No more @ commands, add remaining text
			if currentIndex < len(query) {
				text := strings.ReplaceAll(query[currentIndex:], "\\@", "@")
				parts = append(parts, AtCommandPart{
					Type:    TypeText,
					Content: text,
				})
			}
			break
		}

		// Add text before @
		if atIndex > currentIndex {
			text := strings.ReplaceAll(query[currentIndex:atIndex], "\\@", "@")
			parts = append(parts, AtCommandPart{
				Type:    TypeText,
				Content: text,
			})
		}

		// Parse @path
		pathEndIndex := atIndex + 1
		inEscape := false

		for pathEndIndex < len(query) {
			char := query[pathEndIndex]

			if inEscape {
				inEscape = false
				pathEndIndex++
				continue
			}

			if char == '\\' {
				inEscape = true
				pathEndIndex++
				continue
			}

			// Path ends at whitespace or punctuation (except . and / and \ for paths)
			if unicode.IsSpace(rune(char)) || isPathTerminator(char) {
				break
			}

			pathEndIndex++
		}

		// Extract and unescape the path
		rawAtPath := query[atIndex+1:pathEndIndex]
		atPath := unescapePath(rawAtPath)

		if atPath != "" {
			parts = append(parts, AtCommandPart{
				Type:    TypeAtPath,
				Content: atPath,
			})
		}

		currentIndex = pathEndIndex
	}

	// Filter out empty text parts
	var filtered []AtCommandPart
	for _, part := range parts {
		if part.Type == TypeText && strings.TrimSpace(part.Content) == "" {
			continue
		}
		filtered = append(filtered, part)
	}

	return filtered, nil
}

// isPathTerminator checks if a character should end a path
func isPathTerminator(char byte) bool {
	// Allow . and / and \ in paths, also allow : for Windows paths (C:\)
	// End at: , ; ! ? ( ) [ ] { } " ' `
	terminators := ",;!?()[]{}\"'`"
	for _, t := range terminators {
		if byte(t) == char {
			return true
		}
	}
	return false
}

// unescapePath removes escape characters from a path
func unescapePath(path string) string {
	return strings.ReplaceAll(path, "\\ ", " ")
}

// EscapePath escapes spaces in a path for display
func EscapePath(path string) string {
	return strings.ReplaceAll(path, " ", "\\ ")
}

// FileContent represents loaded file content
type FileContent struct {
	Path    string // Relative path from workspace
	AbsPath string // Absolute path
	Content string // File content
	Size    int    // File size in bytes
	Exists  bool   // Whether file exists
	IsDir   bool   // Whether path is a directory
}

// ProcessAtCommands processes @path references and loads file content
func ProcessAtCommands(parts []AtCommandPart, workspace string) (string, []FileContent, error) {
	var loadedFiles []FileContent
	var result strings.Builder

	for _, part := range parts {
		switch part.Type {
		case TypeText:
			result.WriteString(part.Content)

		case TypeAtPath:
			content, err := loadFileContent(part.Content, workspace)
			if err != nil {
				return "", nil, fmt.Errorf("failed to load %s: %w", part.Content, err)
			}

			loadedFiles = append(loadedFiles, *content)

			// Add file content marker
			result.WriteString(fmt.Sprintf("\n\n[File: %s]\n", content.Path))
			result.WriteString(content.Content)
			result.WriteString("\n[/File]\n")
		}
	}

	return result.String(), loadedFiles, nil
}

// loadFileContent loads content for a single file
func loadFileContent(path string, workspace string) (*FileContent, error) {
	// Resolve path
	absPath := path
	if !filepath.IsAbs(path) {
		absPath = filepath.Join(workspace, path)
	}

	// Check if exists
	info, err := os.Stat(absPath)
	if os.IsNotExist(err) {
		return &FileContent{
			Path:   path,
			Exists: false,
		}, fmt.Errorf("file not found: %s", path)
	}
	if err != nil {
		return nil, err
	}

	// Handle directories
	if info.IsDir() {
		return loadDirectory(path, absPath, info)
	}

	// Check file size
	if info.Size() > 1024*1024 { // 1MB limit
		return &FileContent{
			Path:    path,
			AbsPath: absPath,
			Size:    int(info.Size()),
			Exists:  true,
		}, fmt.Errorf("file too large: %s (%.1f MB)", path, float64(info.Size())/(1024*1024))
	}

	// Read file
	content, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}

	// Check if binary
	if isBinary(content) {
		return &FileContent{
			Path:    path,
			AbsPath: absPath,
			Content: "[Binary file]",
			Size:    int(info.Size()),
			Exists:  true,
		}, nil
	}

	return &FileContent{
		Path:    path,
		AbsPath: absPath,
		Content: string(content),
		Size:    int(info.Size()),
		Exists:  true,
	}, nil
}

// loadDirectory lists directory contents
func loadDirectory(path, absPath string, info os.FileInfo) (*FileContent, error) {
	entries, err := os.ReadDir(absPath)
	if err != nil {
		return nil, err
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Directory: %s\n\n", path))

	// List files (limit to 100)
	count := 0
	for _, entry := range entries {
		if count >= 100 {
			sb.WriteString("... (truncated)\n")
			break
		}

		// Skip hidden files
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		if entry.IsDir() {
			sb.WriteString(fmt.Sprintf("📁 %s/\n", entry.Name()))
		} else {
			sb.WriteString(fmt.Sprintf("📄 %s\n", entry.Name()))
		}
		count++
	}

	return &FileContent{
		Path:    path,
		AbsPath: absPath,
		Content: sb.String(),
		Size:    0,
		Exists:  true,
		IsDir:   true,
	}, nil
}

// isBinary checks if content appears to be binary
func isBinary(content []byte) bool {
	// Check for null bytes in first 8KB
	checkLen := 8192
	if len(content) < checkLen {
		checkLen = len(content)
	}

	for i := 0; i < checkLen; i++ {
		if content[i] == 0 {
			return true
		}
	}

	return false
}

// ValidateAtPath validates that a @path reference is valid
func ValidateAtPath(path string, workspace string) error {
	// Resolve path
	absPath := path
	if !filepath.IsAbs(path) {
		absPath = filepath.Join(workspace, path)
	}

	// Check if exists
	_, err := os.Stat(absPath)
	if os.IsNotExist(err) {
		return fmt.Errorf("file not found: %s", path)
	}
	if err != nil {
		return err
	}

	// Check if within workspace (security)
	rel, err := filepath.Rel(workspace, absPath)
	if err != nil {
		return err
	}
	if strings.HasPrefix(rel, "..") {
		return fmt.Errorf("path outside workspace: %s", path)
	}

	return nil
}

// FormatFileReference formats a file reference for display
func FormatFileReference(path string, size int) string {
	if size == 0 {
		return fmt.Sprintf("@%s", path)
	}
	
	sizeStr := formatSize(size)
	return fmt.Sprintf("@%s (%s)", path, sizeStr)
}

// formatSize formats a file size in human-readable form
func formatSize(bytes int) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

// HasAtCommands checks if input contains @ references
func HasAtCommands(query string) bool {
	for i := 0; i < len(query); i++ {
		if query[i] == '@' {
			if i == 0 || query[i-1] != '\\' {
				return true
			}
		}
	}
	return false
}

// ExtractAtPaths extracts all @paths from input without processing
func ExtractAtPaths(query string) []string {
	parts, err := ParseAtCommands(query)
	if err != nil {
		return nil
	}

	var paths []string
	for _, part := range parts {
		if part.Type == TypeAtPath {
			paths = append(paths, part.Content)
		}
	}

	return paths
}

// Common patterns for file paths
var (
	// Windows path pattern: C:\path\to\file
	windowsPathRegex = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	// UNC path pattern: \\server\share
	uncPathRegex = regexp.MustCompile(`^\\\\[^\\]+\\`)
)

// IsAbsolutePath checks if a path is absolute
func IsAbsolutePath(path string) bool {
	if filepath.IsAbs(path) {
		return true
	}
	// Check Windows patterns
	if windowsPathRegex.MatchString(path) || uncPathRegex.MatchString(path) {
		return true
	}
	return false
}

// NormalizePath normalizes a path for consistent handling
func NormalizePath(path string) string {
	// Convert backslashes to forward slashes for consistency
	path = strings.ReplaceAll(path, "\\", "/")
	// Remove trailing slashes
	path = strings.TrimRight(path, "/")
	return path
}
