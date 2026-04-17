package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/user/aztec/internal/git"
	"github.com/user/aztec/internal/system"
)

// ToolType represents the type of tool
type ToolType string

const (
	ToolTypeTerminal     ToolType = "TERMINAL"
	ToolTypeReadFile     ToolType = "READ_FILE"
	ToolTypeWriteFile    ToolType = "WRITE_FILE"
	ToolTypeEdit         ToolType = "EDIT"
	ToolTypeListFiles    ToolType = "LIST_FILES"
	ToolTypeGlob         ToolType = "GLOB"
	ToolTypeGrep         ToolType = "GREP"
	ToolTypeTodoWrite    ToolType = "TODO_WRITE"
	ToolTypeDone         ToolType = "DONE"
	ToolTypeGitDiff      ToolType = "GIT_DIFF"
	ToolTypeGitStatus    ToolType = "GIT_STATUS"
	ToolTypeGitCommit    ToolType = "GIT_COMMIT"
	ToolTypeGitBranch    ToolType = "GIT_BRANCH"
)

// ToolResult represents the result of a tool execution
type ToolResult struct {
	Success  bool
	Content  string
	Error    string
	Duration time.Duration
	Path     string
	Modified bool
}

// ToolCall represents a tool invocation request
type ToolCall struct {
	Type       ToolType
	Command    string   `json:"command,omitempty"`
	Path       string   `json:"path,omitempty"`
	Content    string   `json:"content,omitempty"`
	OldString  string   `json:"old_string,omitempty"`
	NewString  string   `json:"new_string,omitempty"`
	Pattern    string   `json:"pattern,omitempty"`
	Query      string   `json:"query,omitempty"`
	Todos      []Todo   `json:"todos,omitempty"`
	Recursive  bool     `json:"recursive,omitempty"`
	MaxResults int      `json:"max_results,omitempty"`
	Message    string   `json:"message,omitempty"`    // For git commit
	Branch     string   `json:"branch,omitempty"`     // For git branch
	All        bool     `json:"all,omitempty"`        // For git add all
}

// Todo represents a task item
type Todo struct {
	ID      int    `json:"id"`
	Content string `json:"content"`
	Status  string `json:"status"` // "pending", "in_progress", "completed"
}

// Executor handles tool execution
type Executor struct {
	workspace  string
	timeout    time.Duration
	ptySession *system.PTYSession
}

// NewExecutor creates a new tool executor
func NewExecutor(workspace string, timeoutSeconds int) *Executor {
	return &Executor{
		workspace: workspace,
		timeout:   time.Duration(timeoutSeconds) * time.Second,
	}
}

// SetPTYSession sets the PTY session for terminal commands
func (e *Executor) SetPTYSession(session *system.PTYSession) {
	e.ptySession = session
}

// Execute runs a tool call and returns the result
func (e *Executor) Execute(ctx context.Context, call ToolCall) (*ToolResult, error) {
	startTime := time.Now()

	var result *ToolResult
	var err error

	switch call.Type {
	case ToolTypeTerminal:
		result, err = e.executeTerminal(ctx, call.Command)
	case ToolTypeReadFile:
		result, err = e.executeReadFile(call.Path)
	case ToolTypeWriteFile:
		result, err = e.executeWriteFile(call.Path, call.Content)
	case ToolTypeEdit:
		result, err = e.executeEdit(call.Path, call.OldString, call.NewString)
	case ToolTypeListFiles:
		result, err = e.executeListFiles(call.Path, call.Recursive)
	case ToolTypeGlob:
		result, err = e.executeGlob(call.Pattern)
	case ToolTypeGrep:
		result, err = e.executeGrep(call.Query, call.Path, call.MaxResults)
	case ToolTypeTodoWrite:
		result, err = e.executeTodoWrite(call.Todos)
	case ToolTypeDone:
		result = &ToolResult{
			Success:  true,
			Content:  "Task completed successfully",
			Duration: time.Since(startTime),
		}
	case ToolTypeGitDiff:
		result, err = e.executeGitDiff(call.Path)
	case ToolTypeGitStatus:
		result, err = e.executeGitStatus()
	case ToolTypeGitCommit:
		result, err = e.executeGitCommit(call.Message, call.All)
	case ToolTypeGitBranch:
		result, err = e.executeGitBranch(call.Branch, call.Message)
	default:
		return nil, fmt.Errorf("unknown tool type: %s", call.Type)
	}

	if result != nil {
		result.Duration = time.Since(startTime)
	}

	return result, err
}

// executeTerminal executes a shell command
func (e *Executor) executeTerminal(ctx context.Context, command string) (*ToolResult, error) {
	if e.ptySession == nil {
		return &ToolResult{
			Success: false,
			Error:   "No PTY session available",
		}, nil
	}

	result, err := e.ptySession.Execute(command, e.timeout)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Command execution failed: %v", err),
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: result.Output,
	}, nil
}

// executeReadFile reads a file's contents
func (e *Executor) executeReadFile(path string) (*ToolResult, error) {
	absPath := e.resolvePath(path)

	content, err := os.ReadFile(absPath)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to read file: %v", err),
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: string(content),
		Path:    absPath,
	}, nil
}

// executeWriteFile creates or overwrites a file
func (e *Executor) executeWriteFile(path string, content string) (*ToolResult, error) {
	absPath := e.resolvePath(path)

	// Create directory if it doesn't exist
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to create directory: %v", err),
		}, nil
	}

	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to write file: %v", err),
		}, nil
	}

	return &ToolResult{
		Success:  true,
		Content:  fmt.Sprintf("Successfully wrote to %s", absPath),
		Path:     absPath,
		Modified: true,
	}, nil
}

// executeEdit performs a search-and-replace on a file
func (e *Executor) executeEdit(path string, oldString, newString string) (*ToolResult, error) {
	absPath := e.resolvePath(path)

	content, err := os.ReadFile(absPath)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to read file: %v", err),
		}, nil
	}

	contentStr := string(content)

	// Find the old string
	matchIndex := strings.Index(contentStr, oldString)
	if matchIndex == -1 {
		return &ToolResult{
			Success: false,
			Error:   "Old string not found in file",
		}, nil
	}

	// Check for multiple matches
	if strings.Count(contentStr, oldString) > 1 {
		return &ToolResult{
			Success: false,
			Error:   "Multiple matches found - please be more specific",
		}, nil
	}

	// Apply the replacement
	newContent := contentStr[:matchIndex] + newString + contentStr[matchIndex+len(oldString):]

	if err := os.WriteFile(absPath, []byte(newContent), 0644); err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Failed to write file: %v", err),
		}, nil
	}

	return &ToolResult{
		Success:  true,
		Content:  fmt.Sprintf("Successfully edited %s", absPath),
		Path:     absPath,
		Modified: true,
	}, nil
}

// executeListFiles lists files in a directory
func (e *Executor) executeListFiles(path string, recursive bool) (*ToolResult, error) {
	absPath := e.resolvePath(path)
	if absPath == "" {
		absPath = e.workspace
	}

	var files []string

	if recursive {
		err := filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			// Skip hidden files and directories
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
		if err != nil {
			return &ToolResult{
				Success: false,
				Error:   fmt.Sprintf("Failed to list files: %v", err),
			}, nil
		}
	} else {
		entries, err := os.ReadDir(absPath)
		if err != nil {
			return &ToolResult{
				Success: false,
				Error:   fmt.Sprintf("Failed to read directory: %v", err),
			}, nil
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			files = append(files, entry.Name())
		}
	}

	return &ToolResult{
		Success: true,
		Content: strings.Join(files, "\n"),
		Path:    absPath,
	}, nil
}

// executeGlob finds files matching a pattern
func (e *Executor) executeGlob(pattern string) (*ToolResult, error) {
	// Make pattern absolute if not already
	if !filepath.IsAbs(pattern) {
		pattern = filepath.Join(e.workspace, pattern)
	}

	matches, err := filepath.Glob(pattern)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Invalid glob pattern: %v", err),
		}, nil
	}

	// Convert to relative paths
	relMatches := make([]string, len(matches))
	for i, match := range matches {
		relPath, _ := filepath.Rel(e.workspace, match)
		relMatches[i] = relPath
	}

	if len(relMatches) == 0 {
		return &ToolResult{
			Success: true,
			Content: "No files found matching pattern",
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: strings.Join(relMatches, "\n"),
	}, nil
}

// executeGrep searches for a pattern in files
func (e *Executor) executeGrep(query, path string, maxResults int) (*ToolResult, error) {
	absPath := e.resolvePath(path)
	if absPath == "" {
		absPath = e.workspace
	}

	if maxResults <= 0 {
		maxResults = 50
	}

	var results []string
	count := 0

	err := filepath.Walk(absPath, func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories, hidden files, and common binary files
		if info.IsDir() || strings.HasPrefix(info.Name(), ".") {
			return nil
		}

		// Skip common binary file types
		ext := strings.ToLower(filepath.Ext(filePath))
		binaryExts := []string{".exe", ".dll", ".so", ".bin", ".dat", ".png", ".jpg", ".gif"}
		for _, binExt := range binaryExts {
			if ext == binExt {
				return nil
			}
		}

		// Read file content
		content, err := os.ReadFile(filePath)
		if err != nil {
			return nil
		}

		// Search for query (case-insensitive)
		contentStr := string(content)
		lines := strings.Split(contentStr, "\n")
		for lineNum, line := range lines {
			if strings.Contains(strings.ToLower(line), strings.ToLower(query)) {
				relPath, _ := filepath.Rel(absPath, filePath)
				results = append(results, fmt.Sprintf("%s:%d: %s", relPath, lineNum+1, line))
				count++
				if count >= maxResults {
					return fmt.Errorf("max results reached")
				}
			}
		}

		return nil
	})

	if err != nil && err.Error() != "max results reached" {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Grep failed: %v", err),
		}, nil
	}

	if len(results) == 0 {
		return &ToolResult{
			Success: true,
			Content: "No matches found",
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: strings.Join(results, "\n"),
	}, nil
}

// executeTodoWrite updates the todo list
func (e *Executor) executeTodoWrite(todos []Todo) (*ToolResult, error) {
	// This would typically persist to a file
	// For now, just format the output
	var sb strings.Builder
	sb.WriteString("## Task List\n\n")

	for _, todo := range todos {
		statusIcon := "⬜"
		switch todo.Status {
		case "completed":
			statusIcon = "✅"
		case "in_progress":
			statusIcon = "🔄"
		}
		sb.WriteString(fmt.Sprintf("- %s [%d] %s\n", statusIcon, todo.ID, todo.Content))
	}

	return &ToolResult{
		Success: true,
		Content: sb.String(),
	}, nil
}

// resolvePath resolves a path to an absolute path
func (e *Executor) resolvePath(path string) string {
	if path == "" {
		return e.workspace
	}

	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(e.workspace, path)
}

// ValidateToolCall validates a tool call before execution
func ValidateToolCall(call ToolCall) error {
	switch call.Type {
	case ToolTypeTerminal:
		if call.Command == "" {
			return fmt.Errorf("TERMINAL requires 'command'")
		}
	case ToolTypeReadFile, ToolTypeListFiles:
		if call.Path == "" {
			return fmt.Errorf("%s requires 'path'", call.Type)
		}
	case ToolTypeWriteFile:
		if call.Path == "" {
			return fmt.Errorf("WRITE_FILE requires 'path'")
		}
		if call.Content == "" {
			return fmt.Errorf("WRITE_FILE requires 'content'")
		}
	case ToolTypeEdit:
		if call.Path == "" {
			return fmt.Errorf("EDIT requires 'path'")
		}
		if call.OldString == "" || call.NewString == "" {
			return fmt.Errorf("EDIT requires 'old_string' and 'new_string'")
		}
	case ToolTypeGlob:
		if call.Pattern == "" {
			return fmt.Errorf("GLOB requires 'pattern'")
		}
	case ToolTypeGrep:
		if call.Query == "" {
			return fmt.Errorf("GREP requires 'query'")
		}
	case ToolTypeTodoWrite:
		if len(call.Todos) == 0 {
			return fmt.Errorf("TODO_WRITE requires 'todos'")
		}
	}
	return nil
}

// IsToolSafe checks if a tool is considered safe (read-only)
func IsToolSafe(toolType ToolType) bool {
	safeTools := map[ToolType]bool{
		ToolTypeReadFile:   true,
		ToolTypeListFiles:  true,
		ToolTypeGlob:       true,
		ToolTypeGrep:       true,
		ToolTypeDone:       true,
		ToolTypeGitDiff:    true,
		ToolTypeGitStatus:  true,
		ToolTypeGitBranch:  true,
	}
	return safeTools[toolType]
}

// shouldSkipDir checks if a directory should be skipped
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
	}
	return skipDirs[name]
}

// executeGitDiff returns git diff for a path or all files
func (e *Executor) executeGitDiff(path string) (*ToolResult, error) {
	repo, err := git.Open(e.workspace)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Not a git repository: %v", err),
		}, nil
	}

	diff, err := repo.GetDiff(path)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Git diff failed: %v", err),
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: diff,
	}, nil
}

// executeGitStatus returns git status
func (e *Executor) executeGitStatus() (*ToolResult, error) {
	repo, err := git.Open(e.workspace)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Not a git repository: %v", err),
		}, nil
	}

	entries, err := repo.GetStatus()
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Git status failed: %v", err),
		}, nil
	}

	if len(entries) == 0 {
		return &ToolResult{
			Success: true,
			Content: "Working tree clean",
		}, nil
	}

	var sb strings.Builder
	sb.WriteString("## Git Status\n\n")
	for _, entry := range entries {
		status := "  "
		if entry.Staged {
			status = "S "
		}
		sb.WriteString(fmt.Sprintf("%s%s %s\n", status, entry.Change, entry.Path))
	}

	return &ToolResult{
		Success: true,
		Content: sb.String(),
	}, nil
}

// executeGitCommit creates a git commit
func (e *Executor) executeGitCommit(message string, all bool) (*ToolResult, error) {
	repo, err := git.Open(e.workspace)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Not a git repository: %v", err),
		}, nil
	}

	if message == "" {
		return &ToolResult{
			Success: false,
			Error:   "Commit message is required",
		}, nil
	}

	hash, err := repo.Commit(message, all)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Git commit failed: %v", err),
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: fmt.Sprintf("Committed %s: %s", hash[:8], message),
	}, nil
}

// executeGitBranch handles git branch operations
func (e *Executor) executeGitBranch(branch, message string) (*ToolResult, error) {
	repo, err := git.Open(e.workspace)
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Not a git repository: %v", err),
		}, nil
	}

	// If message is "list", list branches
	if message == "list" {
		branches, err := repo.GetBranches()
		if err != nil {
			return &ToolResult{
				Success: false,
				Error:   fmt.Sprintf("Git branch list failed: %v", err),
			}, nil
		}

		var sb strings.Builder
		sb.WriteString("## Branches\n\n")
		currentBranch, _ := repo.GetCurrentBranch()
		sb.WriteString(fmt.Sprintf("Current: %s\n\n", currentBranch))
		for _, b := range branches {
			if !b.IsRemote {
				marker := "  "
				if b.IsCurrent {
					marker = "* "
				}
				sb.WriteString(fmt.Sprintf("%s%s\n", marker, b.Name))
			}
		}

		return &ToolResult{
			Success: true,
			Content: sb.String(),
		}, nil
	}

	// If branch is specified, create or checkout
	if branch != "" {
		// Try to checkout first, if it fails, create
		err = repo.CheckoutBranch(branch)
		if err != nil {
			// Branch doesn't exist, create it
			err = repo.CreateBranch(branch)
			if err != nil {
				return &ToolResult{
					Success: false,
					Error:   fmt.Sprintf("Git branch create failed: %v", err),
				}, nil
			}
			err = repo.CheckoutBranch(branch)
			if err != nil {
				return &ToolResult{
					Success: false,
					Error:   fmt.Sprintf("Git branch checkout failed: %v", err),
				}, nil
			}
		}

		return &ToolResult{
			Success: true,
			Content: fmt.Sprintf("Switched to branch '%s'", branch),
		}, nil
	}

	// Just return current branch info
	currentBranch, err := repo.GetCurrentBranch()
	if err != nil {
		return &ToolResult{
			Success: false,
			Error:   fmt.Sprintf("Git branch info failed: %v", err),
		}, nil
	}

	return &ToolResult{
		Success: true,
		Content: fmt.Sprintf("Current branch: %s", currentBranch),
	}, nil
}
