// Package completion provides command and file completion for the TUI.
// Inspired by qwen-code's completion system, it supports:
// - File path completion (@src/)
// - Slash command completion (/help)
// - Command history completion (Ctrl+R)
// - Git branch completion
package completion

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sahilm/fuzzy"
)

// CompletionType represents the type of completion
type CompletionType int

const (
	CompletionFile CompletionType = iota
	CompletionCommand
	CompletionHistory
	CompletionGitBranch
	CompletionTool
)

func (t CompletionType) String() string {
	switch t {
	case CompletionFile:
		return "file"
	case CompletionCommand:
		return "command"
	case CompletionHistory:
		return "history"
	case CompletionGitBranch:
		return "git_branch"
	case CompletionTool:
		return "tool"
	default:
		return "unknown"
	}
}

// Completion represents a completion suggestion
type Completion struct {
	Text        string       `json:"text"`
	Display     string       `json:"display"`
	Description string       `json:"description"`
	Type        CompletionType `json:"type"`
	Score       float64      `json:"score,omitempty"`
	Meta        interface{}  `json:"meta,omitempty"`
}

// Completer provides completion suggestions
type Completer struct {
	workspace string
	commands  []SlashCommand
	history   []string
	tools     []string
}

// SlashCommand represents a slash command
type SlashCommand struct {
	Name        string
	Aliases     []string
	Description string
	Usage       string
}

// NewCompleter creates a new completer
func NewCompleter(workspace string) *Completer {
	return &Completer{
		workspace: workspace,
		commands:  getDefaultSlashCommands(),
		history:   make([]string, 0),
		tools:     make([]string, 0),
	}
}

// SetCommands sets the slash commands
func (c *Completer) SetCommands(commands []SlashCommand) {
	c.commands = commands
}

// SetHistory sets the command history
func (c *Completer) SetHistory(history []string) {
	c.history = history
}

// SetTools sets the available tools
func (c *Completer) SetTools(tools []string) {
	c.tools = tools
}

// AddHistory adds an item to history
func (c *Completer) AddHistory(item string) {
	// Avoid duplicates
	for _, h := range c.history {
		if h == item {
			return
		}
	}
	c.history = append(c.history, item)

	// Limit history size
	if len(c.history) > 1000 {
		c.history = c.history[1:]
	}
}

// Complete returns completions for the given input
func (c *Completer) Complete(input string, cursorPos int) []Completion {
	if cursorPos <= 0 || cursorPos > len(input) {
		return nil
	}

	// Get text before cursor
	beforeCursor := input[:cursorPos]

	// Determine completion type
	if strings.HasPrefix(beforeCursor, "@") {
		return c.completeFile(beforeCursor, cursorPos)
	} else if strings.HasPrefix(beforeCursor, "/") {
		return c.completeCommand(beforeCursor, cursorPos)
	}

	return nil
}

// completeFile completes file paths
func (c *Completer) completeFile(input string, cursorPos int) []Completion {
	// Extract path after @
	atIndex := strings.LastIndex(input, "@")
	if atIndex == -1 {
		return nil
	}

	pattern := input[atIndex+1:]

	// Handle directory navigation
	if strings.HasSuffix(pattern, "/") || strings.HasSuffix(pattern, "\\") {
		return c.completeDirectory(pattern)
	}

	// Split into directory and file pattern
	dir, filePattern := splitPath(pattern)

	// Get completions
	var completions []Completion

	// If no directory, search from workspace root
	if dir == "" {
		completions = c.getFilesInDirectory(c.workspace, "")
	} else {
		// Resolve directory
		searchDir := filepath.Join(c.workspace, dir)
		if info, err := os.Stat(searchDir); err == nil && info.IsDir() {
			completions = c.getFilesInDirectory(searchDir, dir)
		} else {
			// Fuzzy match directories
			completions = c.fuzzyMatchDirectories(dir)
		}
	}

	// Filter by file pattern if provided
	if filePattern != "" {
		completions = c.filterByPattern(completions, filePattern)
	}

	return completions
}

// completeDirectory completes directory contents
func (c *Completer) completeDirectory(pattern string) []Completion {
	// Remove trailing slash
	dir := strings.TrimSuffix(pattern, "/")
	dir = strings.TrimSuffix(dir, "\\")

	// Resolve directory
	searchDir := dir
	if !filepath.IsAbs(dir) {
		searchDir = filepath.Join(c.workspace, dir)
	}

	return c.getFilesInDirectory(searchDir, dir)
}

// getFilesInDirectory lists files in a directory
func (c *Completer) getFilesInDirectory(dir, prefix string) []Completion {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var completions []Completion

	// Sort entries
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir() // Directories first
		}
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		// Skip hidden files
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		// Skip common directories
		if entry.IsDir() && shouldSkipDir(entry.Name()) {
			continue
		}

		path := entry.Name()
		if prefix != "" {
			path = filepath.Join(prefix, entry.Name())
		}

		completion := Completion{
			Text: path,
			Display: entry.Name(),
			Type:  CompletionFile,
			Score: 1.0,
		}

		if entry.IsDir() {
			completion.Display += "/"
			completion.Text += "/"
			completion.Description = "Directory"
		} else {
			// Get file info for size
			info, err := entry.Info()
			if err == nil {
				completion.Description = formatSize(info.Size())
				completion.Meta = map[string]int64{"size": info.Size()}
			}
		}

		completions = append(completions, completion)
	}

	return completions
}

// fuzzyMatchDirectories performs fuzzy matching on directories
func (c *Completer) fuzzyMatchDirectories(pattern string) []Completion {
	var completions []Completion

	// Walk workspace and collect directories
	filepath.Walk(c.workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if !info.IsDir() {
			return nil
		}

		// Skip hidden and common directories
		if strings.HasPrefix(info.Name(), ".") || shouldSkipDir(info.Name()) {
			if info.Name() != "." {
				return filepath.SkipDir
			}
			return nil
		}

		// Get relative path
		relPath, _ := filepath.Rel(c.workspace, path)
		if relPath == "." {
			return nil
		}

		// Fuzzy match
		matches := fuzzy.Find(pattern, []string{relPath})
		if len(matches) > 0 && matches[0].Score > 0 {
			completions = append(completions, Completion{
				Text:        relPath,
				Display:     info.Name() + "/",
				Description: "Directory",
				Type:        CompletionFile,
				Score:       float64(matches[0].Score),
			})
		}

		return nil
	})

	// Sort by score
	sort.Slice(completions, func(i, j int) bool {
		return completions[i].Score > completions[j].Score
	})

	return completions
}

// completeCommand completes slash commands
func (c *Completer) completeCommand(input string, cursorPos int) []Completion {
	// Extract command after /
	slashIndex := strings.LastIndex(input, "/")
	if slashIndex == -1 {
		return nil
	}

	pattern := input[slashIndex+1:]

	var completions []Completion

	for _, cmd := range c.commands {
		// Check main name
		if strings.HasPrefix(cmd.Name, pattern) {
			completions = append(completions, Completion{
				Text:        cmd.Name,
				Display:     "/" + cmd.Name,
				Description: cmd.Description,
				Type:        CompletionCommand,
				Score:       1.0,
				Meta:        cmd,
			})
		}

		// Check aliases
		for _, alias := range cmd.Aliases {
			if strings.HasPrefix(alias, pattern) {
				completions = append(completions, Completion{
					Text:        alias,
					Display:     "/" + alias,
					Description: cmd.Description + " (alias: " + cmd.Name + ")",
					Type:        CompletionCommand,
					Score:       0.9,
					Meta:        cmd,
				})
			}
		}
	}

	// Sort by score
	sort.Slice(completions, func(i, j int) bool {
		if completions[i].Score != completions[j].Score {
			return completions[i].Score > completions[j].Score
		}
		return completions[i].Display < completions[j].Display
	})

	return completions
}

// CompleteHistory returns history completions
func (c *Completer) CompleteHistory(pattern string) []Completion {
	if pattern == "" {
		// Return recent history
		var completions []Completion
		start := len(c.history) - 20
		if start < 0 {
			start = 0
		}

		for i := start; i < len(c.history); i++ {
			completions = append(completions, Completion{
				Text:        c.history[i],
				Display:     c.history[i],
				Description: "History",
				Type:        CompletionHistory,
				Score:       float64(i - start),
			})
		}

		return completions
	}

	// Fuzzy match history
	matches := fuzzy.Find(pattern, c.history)

	var completions []Completion
	for _, match := range matches {
		completions = append(completions, Completion{
			Text:        match.Str,
			Display:     match.Str,
			Description: "History",
			Type:        CompletionHistory,
			Score:       float64(match.Score),
		})
	}

	return completions
}

// CompleteGitBranches returns git branch completions
func (c *Completer) CompleteGitBranches(pattern string) []Completion {
	// Find git directory
	gitDir := findGitDir(c.workspace)
	if gitDir == "" {
		return nil
	}

	// Read branches from refs
	branches := readGitBranches(gitDir)

	var completions []Completion
	for _, branch := range branches {
		if pattern == "" || strings.HasPrefix(branch, pattern) {
			completions = append(completions, Completion{
				Text:        branch,
				Display:     branch,
				Description: "Git branch",
				Type:        CompletionGitBranch,
				Score:       1.0,
			})
		}
	}

	return completions
}

// CompleteTools returns tool completions
func (c *Completer) CompleteTools(pattern string) []Completion {
	var completions []Completion

	for _, tool := range c.tools {
		if pattern == "" || strings.HasPrefix(strings.ToLower(tool), strings.ToLower(pattern)) {
			completions = append(completions, Completion{
				Text:        tool,
				Display:     tool,
				Description: "Tool",
				Type:        CompletionTool,
				Score:       1.0,
			})
		}
	}

	return completions
}

// filterByPattern filters completions by a pattern
func (c *Completer) filterByPattern(completions []Completion, pattern string) []Completion {
	if pattern == "" {
		return completions
	}

	var filtered []Completion
	pattern = strings.ToLower(pattern)

	for _, comp := range completions {
		display := strings.ToLower(comp.Display)
		if strings.HasPrefix(display, pattern) || strings.Contains(display, pattern) {
			filtered = append(filtered, comp)
		}
	}

	return filtered
}

// Helper functions

func splitPath(path string) (dir, file string) {
	lastSep := strings.LastIndexAny(path, "/\\")
	if lastSep == -1 {
		return "", path
	}
	return path[:lastSep], path[lastSep+1:]
}

func shouldSkipDir(name string) bool {
	skipDirs := map[string]bool{
		"node_modules":  true,
		"vendor":        true,
		"__pycache__":   true,
		".venv":         true,
		"venv":          true,
		"dist":          true,
		"build":         true,
		".idea":         true,
		".vscode":       true,
		"target":        true,
		"bin":           true,
		"obj":           true,
		".git":          true,
	}
	return skipDirs[name]
}

func formatSize(size int64) string {
	if size < 1024 {
		return string(rune(size)) + " B"
	}
	if size < 1024*1024 {
		return string(rune(size/1024)) + " KB"
	}
	return string(rune(size/(1024*1024))) + " MB"
}

func findGitDir(path string) string {
	for {
		gitDir := filepath.Join(path, ".git")
		if info, err := os.Stat(gitDir); err == nil && info.IsDir() {
			return gitDir
		}

		parent := filepath.Dir(path)
		if parent == path {
			return ""
		}
		path = parent
	}
}

func readGitBranches(gitDir string) []string {
	var branches []string

	// Read heads
	headsDir := filepath.Join(gitDir, "refs", "heads")
	entries, err := os.ReadDir(headsDir)
	if err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				branches = append(branches, entry.Name())
			}
		}
	}

	// Read HEAD file for current branch
	headFile := filepath.Join(gitDir, "HEAD")
	headContent, err := os.ReadFile(headFile)
	if err == nil {
		content := strings.TrimSpace(string(headContent))
		if strings.HasPrefix(content, "ref: refs/heads/") {
			currentBranch := strings.TrimPrefix(content, "ref: refs/heads/")
			// Add current branch at the beginning if not already present
			found := false
			for _, b := range branches {
				if b == currentBranch {
					found = true
					break
				}
			}
			if !found {
				branches = append([]string{currentBranch}, branches...)
			}
		}
	}

	return branches
}

func getDefaultSlashCommands() []SlashCommand {
	return []SlashCommand{
		{Name: "help", Aliases: []string{"h"}, Description: "Show help message", Usage: "/help [command]"},
		{Name: "quit", Aliases: []string{"exit", "q"}, Description: "Exit Aztec", Usage: "/quit"},
		{Name: "clear", Aliases: []string{"c"}, Description: "Clear conversation history", Usage: "/clear"},
		{Name: "status", Aliases: []string{"s"}, Description: "Show session statistics", Usage: "/status"},
		{Name: "sessions", Aliases: nil, Description: "List saved sessions", Usage: "/sessions"},
		{Name: "export", Aliases: nil, Description: "Export session to markdown", Usage: "/export [session-id]"},
		{Name: "config", Aliases: nil, Description: "Show current configuration", Usage: "/config"},
		{Name: "model", Aliases: nil, Description: "Show current model", Usage: "/model"},
		{Name: "shell", Aliases: nil, Description: "Enter shell mode", Usage: "/shell"},
		{Name: "theme", Aliases: nil, Description: "Change theme", Usage: "/theme <name>"},
		{Name: "approval", Aliases: nil, Description: "Set approval mode", Usage: "/approval <confirm|auto|yolo>"},
	}
}
