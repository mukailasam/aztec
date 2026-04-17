// Package permission provides a rule-based permission system for tools.
// Inspired by qwen-code's permission system, it supports:
// - Rule-based permissions (tool patterns, path patterns)
// - Permission levels (Allow/Ask/Deny)
// - Path-based restrictions
// - Command blocking
package permission

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/user/aztec/internal/toolbase"
)

// PermissionManager manages tool permissions
type PermissionManager struct {
	mu sync.RWMutex

	// Default permission for unknown tools
	defaultPermission toolbase.PermissionLevel

	// Rules are evaluated in order, first match wins
	rules []*PermissionRule

	// Blocked commands (for TERMINAL tool)
	blockedCommands []string

	// Allowed directories (for file operations)
	allowedDirectories []string

	// Workspace root
	workspace string
}

// PermissionRule defines a permission rule
type PermissionRule struct {
	// ToolPattern matches tool names (supports * wildcard)
	ToolPattern string

	// PathPattern matches file paths (supports * and ** wildcards)
	PathPattern string

	// CommandPattern matches shell commands (for TERMINAL tool)
	CommandPattern string

	// Decision is the permission level
	Decision toolbase.PermissionLevel

	// Description for debugging
	Description string

	// Compiled regexes
	toolRegex   *regexp.Regexp
	pathRegex   *regexp.Regexp
	commandRegex *regexp.Regexp
}

// NewPermissionManager creates a new permission manager
func NewPermissionManager(workspace string) *PermissionManager {
	return &PermissionManager{
		defaultPermission: toolbase.PermissionAsk,
		workspace:         workspace,
		rules:             make([]*PermissionRule, 0),
		blockedCommands:   make([]string, 0),
		allowedDirectories: make([]string, 0),
	}
}

// SetDefaultPermission sets the default permission for unknown tools
func (m *PermissionManager) SetDefaultPermission(level toolbase.PermissionLevel) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.defaultPermission = level
}

// AddRule adds a permission rule
func (m *PermissionManager) AddRule(rule *PermissionRule) error {
	if err := rule.compilePatterns(); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.rules = append(m.rules, rule)
	return nil
}

// AddRules adds multiple permission rules
func (m *PermissionManager) AddRules(rules []*PermissionRule) error {
	for _, rule := range rules {
		if err := m.AddRule(rule); err != nil {
			return err
		}
	}
	return nil
}

// GetPermission returns the permission level for a tool call
func (m *PermissionManager) GetPermission(toolName string, params map[string]interface{}) toolbase.PermissionLevel {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Extract path from params if present
	path := ""
	if p, ok := params["path"].(string); ok {
		path = p
	}

	// Extract command from params if present (for TERMINAL tool)
	command := ""
	if c, ok := params["command"].(string); ok {
		command = c
	}

	// Evaluate rules in order, first match wins
	for _, rule := range m.rules {
		if rule.matches(toolName, path, command) {
			return rule.Decision
		}
	}

	// Check blocked commands
	if toolName == "TERMINAL" && command != "" {
		if m.isCommandBlocked(command) {
			return toolbase.PermissionDeny
		}
	}

	// Check allowed directories
	if path != "" && len(m.allowedDirectories) > 0 {
		if !m.isPathAllowed(path) {
			return toolbase.PermissionDeny
		}
	}

	// Return default permission
	return m.defaultPermission
}

// BlockCommand adds a command to the blocked list
func (m *PermissionManager) BlockCommand(command string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blockedCommands = append(m.blockedCommands, command)
}

// BlockCommands adds multiple commands to the blocked list
func (m *PermissionManager) BlockCommands(commands []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blockedCommands = append(m.blockedCommands, commands...)
}

// AllowDirectory adds a directory to the allowed list
func (m *PermissionManager) AllowDirectory(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.allowedDirectories = append(m.allowedDirectories, dir)
}

// AllowDirectories adds multiple directories to the allowed list
func (m *PermissionManager) AllowDirectories(dirs []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.allowedDirectories = append(m.allowedDirectories, dirs...)
}

// isCommandBlocked checks if a command is blocked
func (m *PermissionManager) isCommandBlocked(command string) bool {
	for _, blocked := range m.blockedCommands {
		if matchesPattern(command, blocked) {
			return true
		}
	}
	return false
}

// isPathAllowed checks if a path is within allowed directories
func (m *PermissionManager) isPathAllowed(path string) bool {
	// Resolve to absolute path
	absPath := path
	if !filepath.IsAbs(path) {
		absPath = filepath.Join(m.workspace, path)
	}
	absPath = filepath.Clean(absPath)

	// Check against allowed directories
	for _, allowed := range m.allowedDirectories {
		allowedAbs := allowed
		if !filepath.IsAbs(allowed) {
			allowedAbs = filepath.Join(m.workspace, allowed)
		}
		allowedAbs = filepath.Clean(allowedAbs)

		// Check if path is within allowed directory
		if strings.HasPrefix(absPath, allowedAbs) {
			return true
		}
	}

	return false
}

// GetRules returns all rules
func (m *PermissionManager) GetRules() []*PermissionRule {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*PermissionRule, len(m.rules))
	copy(result, m.rules)
	return result
}

// GetBlockedCommands returns blocked commands
func (m *PermissionManager) GetBlockedCommands() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]string, len(m.blockedCommands))
	copy(result, m.blockedCommands)
	return result
}

// GetAllowedDirectories returns allowed directories
func (m *PermissionManager) GetAllowedDirectories() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]string, len(m.allowedDirectories))
	copy(result, m.allowedDirectories)
	return result
}

// PermissionRule methods

// compilePatterns compiles regex patterns for the rule
func (r *PermissionRule) compilePatterns() error {
	var err error

	// Compile tool pattern
	if r.ToolPattern != "" {
		r.toolRegex, err = patternToRegex(r.ToolPattern)
		if err != nil {
			return fmt.Errorf("invalid tool pattern: %w", err)
		}
	}

	// Compile path pattern
	if r.PathPattern != "" {
		r.pathRegex, err = patternToRegex(r.PathPattern)
		if err != nil {
			return fmt.Errorf("invalid path pattern: %w", err)
		}
	}

	// Compile command pattern
	if r.CommandPattern != "" {
		r.commandRegex, err = patternToRegex(r.CommandPattern)
		if err != nil {
			return fmt.Errorf("invalid command pattern: %w", err)
		}
	}

	return nil
}

// matches checks if the rule matches the given tool/path/command
func (r *PermissionRule) matches(toolName, path, command string) bool {
	// Check tool pattern
	if r.toolRegex != nil && !r.toolRegex.MatchString(toolName) {
		return false
	}

	// Check path pattern
	if r.pathRegex != nil && (path == "" || !r.pathRegex.MatchString(path)) {
		return false
	}

	// Check command pattern
	if r.commandRegex != nil && (command == "" || !r.commandRegex.MatchString(command)) {
		return false
	}

	return true
}

// NewRule creates a new permission rule
func NewRule(toolPattern string, decision toolbase.PermissionLevel) *PermissionRule {
	return &PermissionRule{
		ToolPattern: toolPattern,
		Decision:    decision,
	}
}

// WithPath adds a path pattern to the rule
func (r *PermissionRule) WithPath(pattern string) *PermissionRule {
	r.PathPattern = pattern
	return r
}

// WithCommand adds a command pattern to the rule
func (r *PermissionRule) WithCommand(pattern string) *PermissionRule {
	r.CommandPattern = pattern
	return r
}

// WithDescription adds a description to the rule
func (r *PermissionRule) WithDescription(desc string) *PermissionRule {
	r.Description = desc
	return r
}

// Helper functions

// patternToRegex converts a glob-like pattern to a regex
func patternToRegex(pattern string) (*regexp.Regexp, error) {
	// Escape special regex characters except * and **
	var sb strings.Builder
	sb.WriteString("^")

	i := 0
	for i < len(pattern) {
		c := pattern[i]

		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				// ** matches anything including /
				sb.WriteString(".*")
				i += 2
			} else {
				// * matches anything except /
				sb.WriteString("[^/]*")
				i++
			}
		case '?':
			sb.WriteString(".")
			i++
		case '.':
			sb.WriteString("\\.")
			i++
		case '/':
			sb.WriteString("/")
			i++
		case '\\':
			sb.WriteString("\\\\")
			i++
		case '^':
			sb.WriteString("\\^")
			i++
		case '$':
			sb.WriteString("\\$")
			i++
		case '+':
			sb.WriteString("\\+")
			i++
		case '(':
			sb.WriteString("\\(")
			i++
		case ')':
			sb.WriteString("\\)")
			i++
		case '[':
			sb.WriteString("\\[")
			i++
		case ']':
			sb.WriteString("\\]")
			i++
		case '{':
			sb.WriteString("\\{")
			i++
		case '}':
			sb.WriteString("\\}")
			i++
		default:
			sb.WriteByte(c)
			i++
		}
	}

	sb.WriteString("$")

	return regexp.Compile(sb.String())
}

// matchesPattern checks if a string matches a glob-like pattern
func matchesPattern(s, pattern string) bool {
	regex, err := patternToRegex(pattern)
	if err != nil {
		return false
	}
	return regex.MatchString(s)
}

// DefaultRules returns a set of sensible default rules
func DefaultRules() []*PermissionRule {
	return []*PermissionRule{
		// Read operations are safe
		NewRule("READ_FILE", toolbase.PermissionAllow).
			WithPath("**/*"),

		NewRule("LIST_FILES", toolbase.PermissionAllow).
			WithPath("**/*"),

		NewRule("GLOB", toolbase.PermissionAllow),

		NewRule("GREP", toolbase.PermissionAllow),

		// Write operations need confirmation
		NewRule("WRITE_FILE", toolbase.PermissionAsk).
			WithPath("**/*"),

		NewRule("EDIT", toolbase.PermissionAsk).
			WithPath("**/*"),

		// Terminal commands need confirmation
		NewRule("TERMINAL", toolbase.PermissionAsk),

		// Git read operations are safe
		NewRule("GIT_STATUS", toolbase.PermissionAllow),
		NewRule("GIT_DIFF", toolbase.PermissionAllow),
		NewRule("GIT_BRANCH", toolbase.PermissionAllow),

		// Git write operations need confirmation
		NewRule("GIT_COMMIT", toolbase.PermissionAsk),
	}
}

// SafeRules returns rules for safe-only mode (read-only)
func SafeRules() []*PermissionRule {
	return []*PermissionRule{
		// Only read operations allowed
		NewRule("READ_FILE", toolbase.PermissionAllow),
		NewRule("LIST_FILES", toolbase.PermissionAllow),
		NewRule("GLOB", toolbase.PermissionAllow),
		NewRule("GREP", toolbase.PermissionAllow),
		NewRule("GIT_STATUS", toolbase.PermissionAllow),
		NewRule("GIT_DIFF", toolbase.PermissionAllow),

		// Everything else denied
		NewRule("*", toolbase.PermissionDeny),
	}
}

// YOLORules returns rules for YOLO mode (auto-approve everything)
func YOLORules() []*PermissionRule {
	return []*PermissionRule{
		// Allow everything
		NewRule("*", toolbase.PermissionAllow),
	}
}

// PermissionCheck represents a permission check result
type PermissionCheck struct {
	ToolName      string
	Params        map[string]interface{}
	Decision      toolbase.PermissionLevel
	MatchingRule  *PermissionRule
	Reason        string
}

// CheckPermission performs a detailed permission check
func (m *PermissionManager) CheckPermission(toolName string, params map[string]interface{}) *PermissionCheck {
	m.mu.RLock()
	defer m.mu.RUnlock()

	check := &PermissionCheck{
		ToolName: toolName,
		Params:   params,
	}

	path := ""
	if p, ok := params["path"].(string); ok {
		path = p
	}

	command := ""
	if c, ok := params["command"].(string); ok {
		command = c
	}

	// Evaluate rules
	for _, rule := range m.rules {
		if rule.matches(toolName, path, command) {
			check.Decision = rule.Decision
			check.MatchingRule = rule
			check.Reason = rule.Description
			if check.Reason == "" {
				check.Reason = fmt.Sprintf("Matched rule: %s -> %s", rule.ToolPattern, rule.Decision)
			}
			return check
		}
	}

	// Check blocked commands
	if toolName == "TERMINAL" && command != "" && m.isCommandBlocked(command) {
		check.Decision = toolbase.PermissionDeny
		check.Reason = fmt.Sprintf("Command blocked: %s", command)
		return check
	}

	// Check allowed directories
	if path != "" && len(m.allowedDirectories) > 0 && !m.isPathAllowed(path) {
		check.Decision = toolbase.PermissionDeny
		check.Reason = fmt.Sprintf("Path outside allowed directories: %s", path)
		return check
	}

	// Default
	check.Decision = m.defaultPermission
	check.Reason = "Default permission"

	return check
}

// ValidatePath validates that a path is safe to access
func (m *PermissionManager) ValidatePath(path string) error {
	// Check for path traversal
	cleanPath := filepath.Clean(path)
	if strings.HasPrefix(cleanPath, "..") {
		return fmt.Errorf("path traversal detected: %s", path)
	}

	// Check if within workspace (if workspace is set)
	if m.workspace != "" {
		absPath := path
		if !filepath.IsAbs(path) {
			absPath = filepath.Join(m.workspace, path)
		}
		absPath = filepath.Clean(absPath)

		absWorkspace := filepath.Clean(m.workspace)
		if !strings.HasPrefix(absPath, absWorkspace) {
			return fmt.Errorf("path outside workspace: %s", path)
		}
	}

	// Check file exists and is not a symlink to sensitive location
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // File doesn't exist yet (for write operations)
		}
		return err
	}

	// Check for symlinks
	if info.Mode()&os.ModeSymlink != 0 {
		// Resolve symlink and check target
		target, err := os.Readlink(path)
		if err != nil {
			return fmt.Errorf("failed to read symlink: %w", err)
		}

		// Validate target
		return m.ValidatePath(target)
	}

	return nil
}
