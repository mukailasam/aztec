package filesearch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sahilm/fuzzy"
)

// FileSearch provides fuzzy file search capabilities
type FileSearch struct {
	mu          sync.RWMutex
	workspace   string
	files       []string
	directories []string
	initialized bool
}

// SearchResult represents a matched file or directory
type SearchResult struct {
	Path        string
	IsDirectory bool
	MatchedIndex int
	Score       float64
	Preview     string // File preview (first few lines)
	Size        int64  // File size in bytes
}

// NewFileSearch creates a new file search instance
func NewFileSearch(workspace string) *FileSearch {
	return &FileSearch{
		workspace: workspace,
		files:     make([]string, 0),
		directories: make([]string, 0),
	}
}

// Initialize scans the workspace and builds the file index
func (fs *FileSearch) Initialize() error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	if fs.initialized {
		return nil
	}

	fs.files = make([]string, 0)
	fs.directories = make([]string, 0)

	err := filepath.Walk(fs.workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors, continue walking
		}

		// Skip hidden directories and common ignore patterns
		if info.IsDir() && shouldSkipDir(info.Name()) {
			return filepath.SkipDir
		}

		// Skip hidden files
		if strings.HasPrefix(info.Name(), ".") && info.Name() != "." {
			return nil
		}

		// Get relative path
		relPath, err := filepath.Rel(fs.workspace, path)
		if err != nil {
			return nil
		}

		if info.IsDir() {
			fs.directories = append(fs.directories, relPath)
		} else {
			fs.files = append(fs.files, relPath)
		}

		return nil
	})

	if err != nil {
		return err
	}

	fs.initialized = true
	return nil
}

// Search performs a fuzzy search for the given pattern
func (fs *FileSearch) Search(pattern string) []SearchResult {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if !fs.initialized {
		return nil
	}

	// Remove @ prefix if present
	pattern = strings.TrimPrefix(pattern, "@")
	
	// Handle directory navigation (e.g., "src/" should show contents)
	if strings.HasSuffix(pattern, "/") || strings.HasSuffix(pattern, "\\") {
		return fs.searchDirectory(pattern)
	}

	// Split pattern to get base directory and file pattern
	dirPattern, filePattern := splitPattern(pattern)

	var allItems []string
	var allIsDir []bool

	// If we have a directory pattern, search within it
	if dirPattern != "" {
		// Find matching directories
		matchedDirs := fs.fuzzyMatch(dirPattern, fs.directories)
		for _, dir := range matchedDirs {
			// Add files within this directory
			prefix := dir + string(filepath.Separator)
			for _, file := range fs.files {
				if strings.HasPrefix(file, prefix) {
					allItems = append(allItems, file)
					allIsDir = append(allIsDir, false)
				}
			}
			// Add subdirectories
			for _, dir2 := range fs.directories {
				if strings.HasPrefix(dir2, prefix) && dir2 != dir {
					allItems = append(allItems, dir2)
					allIsDir = append(allIsDir, true)
				}
			}
		}
	} else {
		// Search all files and directories
		allItems = append(allItems, fs.files...)
		allItems = append(allItems, fs.directories...)
		allIsDir = append(allIsDir, make([]bool, len(fs.files))...)
		allIsDir = append(allIsDir, make([]bool, len(fs.directories))...)
		for i := range fs.directories {
			allIsDir[len(fs.files)+i] = true
		}
	}

	// Fuzzy match against file pattern
	if filePattern == "" {
		// No file pattern, return all items in matched directories
		results := make([]SearchResult, len(allItems))
		for i, item := range allItems {
			results[i] = SearchResult{
				Path:        item,
				IsDirectory: allIsDir[i],
				MatchedIndex: 0,
				Score:       1.0,
			}
		}
		return results
	}

	// Perform fuzzy matching
	matches := fs.fuzzyMatch(filePattern, allItems)

	results := make([]SearchResult, len(matches))
	for i, match := range matches {
		idx := indexOf(allItems, match)
		results[i] = SearchResult{
			Path:        match,
			IsDirectory: allIsDir[idx],
			MatchedIndex: 0, // Would need more complex logic for exact match positions
			Score:       1.0,
		}
	}

	return results
}

// searchDirectory returns contents of a specific directory
func (fs *FileSearch) searchDirectory(dirPattern string) []SearchResult {
	dirPattern = strings.TrimSuffix(dirPattern, "/")
	dirPattern = strings.TrimSuffix(dirPattern, "\\")

	var results []SearchResult
	prefix := dirPattern + string(filepath.Separator)

	// Find matching files
	for _, file := range fs.files {
		if strings.HasPrefix(file, prefix) {
			// Get relative path within the directory
			relPath := strings.TrimPrefix(file, prefix)
			if !strings.Contains(relPath, string(filepath.Separator)) {
				results = append(results, SearchResult{
					Path:        file,
					IsDirectory: false,
					Score:       1.0,
				})
			}
		}
	}

	// Find matching subdirectories
	for _, dir := range fs.directories {
		if strings.HasPrefix(dir, prefix) && dir != dirPattern {
			relPath := strings.TrimPrefix(dir, prefix)
			if !strings.Contains(relPath, string(filepath.Separator)) {
				results = append(results, SearchResult{
					Path:        dir,
					IsDirectory: true,
					Score:       1.0,
				})
			}
		}
	}

	// Sort: directories first, then files
	sort.Slice(results, func(i, j int) bool {
		if results[i].IsDirectory != results[j].IsDirectory {
			return results[i].IsDirectory
		}
		return results[i].Path < results[j].Path
	})

	return results
}

// fuzzyMatch performs fuzzy matching using the sahilm/fuzzy library
func (fs *FileSearch) fuzzyMatch(pattern string, items []string) []string {
	if pattern == "" {
		return items
	}

	matches := fuzzy.Find(pattern, items)

	// Sort by score (higher is better)
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Score > matches[j].Score
	})

	results := make([]string, len(matches))
	for i, match := range matches {
		results[i] = match.Str
	}

	return results
}

// GetCompletions returns completion suggestions for a partial path
func (fs *FileSearch) GetCompletions(partialPath string) []SearchResult {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if !fs.initialized {
		return nil
	}

	partialPath = strings.TrimPrefix(partialPath, "@")

	// Get directory containing the partial path
	dir := filepath.Dir(partialPath)
	prefix := filepath.Base(partialPath)

	var searchIn []string
	if dir == "." {
		// Search from root
		searchIn = append(fs.directories, fs.files...)
	} else {
		// Search within directory
		for _, file := range fs.files {
			if strings.HasPrefix(file, dir+string(filepath.Separator)) {
				searchIn = append(searchIn, file)
			}
		}
		for _, dir2 := range fs.directories {
			if strings.HasPrefix(dir2, dir+string(filepath.Separator)) || dir2 == dir {
				searchIn = append(searchIn, dir2)
			}
		}
	}

	var results []SearchResult
	for _, item := range searchIn {
		base := filepath.Base(item)
		if strings.HasPrefix(strings.ToLower(base), strings.ToLower(prefix)) {
			result := SearchResult{
				Path:        item,
				IsDirectory: filepath.Ext(item) == "",
				Score:       1.0,
			}
			
			// Add preview for files
			if !result.IsDirectory {
				preview, size := fs.getFilePreview(item)
				result.Preview = preview
				result.Size = size
			}
			
			results = append(results, result)
		}
	}

	// Sort: directories first, then alphabetically
	sort.Slice(results, func(i, j int) bool {
		if results[i].IsDirectory != results[j].IsDirectory {
			return results[i].IsDirectory
		}
		return results[i].Path < results[j].Path
	})

	return results
}

// getFilePreview returns a preview of the file content
func (fs *FileSearch) getFilePreview(path string) (string, int64) {
	fullPath := filepath.Join(fs.workspace, path)
	
	info, err := os.Stat(fullPath)
	if err != nil {
		return "", 0
	}
	
	size := info.Size()
	
	// Skip large files
	if size > 1024*1024 { // 1MB
		return fmt.Sprintf("File too large (%.1f MB)", float64(size)/(1024*1024)), size
	}
	
	// Skip binary files
	if isBinaryFile(fullPath) {
		return "Binary file", size
	}
	
	content, err := os.ReadFile(fullPath)
	if err != nil {
		return "", size
	}
	
	lines := strings.Split(string(content), "\n")
	previewLines := 3
	if len(lines) < previewLines {
		previewLines = len(lines)
	}
	
	var preview strings.Builder
	for i := 0; i < previewLines; i++ {
		line := strings.TrimSpace(lines[i])
		if len(line) > 60 {
			line = line[:60] + "..."
		}
		preview.WriteString(line)
		if i < previewLines-1 {
			preview.WriteString(" | ")
		}
	}
	
	return preview.String(), size
}

// isBinaryFile checks if a file is binary
func isBinaryFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return true
	}
	defer file.Close()
	
	buffer := make([]byte, 512)
	_, err = file.Read(buffer)
	if err != nil {
		return true
	}
	
	// Check for null bytes (common in binary files)
	for i := 0; i < len(buffer); i++ {
		if buffer[i] == 0 {
			return true
		}
	}
	
	return false
}

// Helper functions

func shouldSkipDir(name string) bool {
	skipDirs := map[string]bool{
		".git":         true,
		"node_modules": true,
		"vendor":       true,
		"__pycache__":  true,
		".venv":        true,
		"venv":         true,
		"dist":         true,
		"build":        true,
		".idea":        true,
		".vscode":      true,
		"target":       true,
		"bin":          true,
		"obj":          true,
	}
	return skipDirs[name]
}

func splitPattern(pattern string) (dir, file string) {
	lastSep := strings.LastIndexAny(pattern, "/\\")
	if lastSep == -1 {
		return "", pattern
	}
	return pattern[:lastSep], pattern[lastSep+1:]
}

func indexOf(slice []string, item string) int {
	for i, v := range slice {
		if v == item {
			return i
		}
	}
	return -1
}
