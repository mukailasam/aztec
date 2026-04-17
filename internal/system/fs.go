package system

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileResult holds the result of a file operation
type FileResult struct {
	Content  string
	Path     string
	Modified bool
	Exists   bool
}

// ReadFile reads the entire content of a file
func ReadFile(path string) (*FileResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	// Check if file exists
	info, err := os.Stat(absPath)
	if os.IsNotExist(err) {
		return &FileResult{
			Path:   absPath,
			Exists: false,
		}, fmt.Errorf("file does not exist: %s", absPath)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	if info.IsDir() {
		return nil, fmt.Errorf("path is a directory: %s", absPath)
	}

	content, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return &FileResult{
		Content:  string(content),
		Path:     absPath,
		Exists:   true,
		Modified: false,
	}, nil
}

// ListFiles lists files in a directory with optional recursion
func ListFiles(path string, recursive bool) (*FileResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	var files []string

	if recursive {
		err = filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			// Skip hidden files and common ignore patterns
			if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			// Skip common directories
			if info.IsDir() && shouldSkipDir(info.Name()) {
				return filepath.SkipDir
			}
			relPath, _ := filepath.Rel(absPath, path)
			files = append(files, relPath)
			return nil
		})
	} else {
		entries, err := os.ReadDir(absPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read directory: %w", err)
		}
		for _, entry := range entries {
			// Skip hidden files
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			files = append(files, entry.Name())
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to list files: %w", err)
	}

	return &FileResult{
		Content: strings.Join(files, "\n"),
		Path:    absPath,
		Exists:  true,
	}, nil
}

// SurgicalEdit performs a precise search-and-replace on a file
// It requires an exact match of oldBlock before applying changes
func SurgicalEdit(path string, oldBlock string, newBlock string) (*FileResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	// Read current content
	content, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	contentStr := string(content)

	// Find exact match for oldBlock
	matchIndex := strings.Index(contentStr, oldBlock)
	if matchIndex == -1 {
		return nil, fmt.Errorf("oldBlock not found in file - cannot apply surgical edit")
	}

	// Check for multiple matches (ambiguous)
	if strings.Count(contentStr, oldBlock) > 1 {
		return nil, fmt.Errorf("multiple matches found for oldBlock - please be more specific")
	}

	// Apply the replacement
	newContent := contentStr[:matchIndex] + newBlock + contentStr[matchIndex+len(oldBlock):]

	// Write back to file
	if err := os.WriteFile(absPath, []byte(newContent), 0644); err != nil {
		return nil, fmt.Errorf("failed to write file: %w", err)
	}

	return &FileResult{
		Content:  newContent,
		Path:     absPath,
		Modified: true,
		Exists:   true,
	}, nil
}

// WriteFile creates or overwrites a file
func WriteFile(path string, content string) (*FileResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	// Create directory if it doesn't exist
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return nil, fmt.Errorf("failed to write file: %w", err)
	}

	return &FileResult{
		Content:  content,
		Path:     absPath,
		Modified: true,
		Exists:   true,
	}, nil
}

// FileExists checks if a file exists
func FileExists(path string) (bool, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}

	info, err := os.Stat(absPath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return !info.IsDir(), nil
}

// GlobFiles finds files matching a glob pattern
func GlobFiles(pattern string) (*FileResult, error) {
	absPattern, err := filepath.Abs(pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve pattern: %w", err)
	}

	matches, err := filepath.Glob(absPattern)
	if err != nil {
		return nil, fmt.Errorf("invalid glob pattern: %w", err)
	}

	// Convert to relative paths
	workspace, _ := os.Getwd()
	relMatches := make([]string, len(matches))
	for i, match := range matches {
		relPath, _ := filepath.Rel(workspace, match)
		relMatches[i] = relPath
	}

	return &FileResult{
		Content: strings.Join(relMatches, "\n"),
		Path:    absPattern,
		Exists:  true,
	}, nil
}

// shouldSkipDir checks if a directory should be skipped
func shouldSkipDir(name string) bool {
	skipDirs := map[string]bool{
		".git":        true,
		"node_modules": true,
		"vendor":      true,
		"__pycache__": true,
		".venv":       true,
		"venv":        true,
		"dist":        true,
		"build":       true,
		".idea":       true,
		".vscode":     true,
	}
	return skipDirs[name]
}
