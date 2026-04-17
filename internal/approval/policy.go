// Package approval provides granular approval policies for tool execution.
// Inspired by codex's approval system with support for path-based rules and trust levels.
package approval

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// ApprovalMode defines the overall approval strategy
type ApprovalMode string

const (
	// ModeNever - Never ask for approval (YOLO mode)
	ModeNever ApprovalMode = "never"

	// ModeOnRequest - Ask for approval on request (default)
	ModeOnRequest ApprovalMode = "on-request"

	// ModeUnlessTrusted - Ask unless tool/path is trusted
	ModeUnlessTrusted ApprovalMode = "unless-trusted"

	// ModeGranular - Use granular per-tool/path rules
	ModeGranular ApprovalMode = "granular"
)

// ApprovalRequirement is the result of an approval check
type ApprovalRequirement struct {
	NeedsApproval bool     `json:"needs_approval"`
	Reason        string   `json:"reason,omitempty"`
	AutoApprove   bool     `json:"auto_approve,omitempty"`
	Blocked       bool     `json:"blocked,omitempty"`
	BlockReason   string   `json:"block_reason,omitempty"`
}

// Policy defines approval rules for tool execution
type Policy struct {
	Mode ApprovalMode `json:"mode"`

	// AutoApproveTools lists tools that never require approval
	AutoApproveTools []string `json:"auto_approve_tools,omitempty"`

	// RequireApprovalTools lists tools that always require approval
	RequireApprovalTools []string `json:"require_approval_tools,omitempty"`

	// BlockedTools lists tools that are never allowed
	BlockedTools []string `json:"blocked_tools,omitempty"`

	// AutoApprovePatterns lists file patterns that auto-approve (glob-style)
	AutoApprovePatterns []string `json:"auto_approve_patterns,omitempty"`

	// RequireApprovalPatterns lists file patterns that require approval
	RequireApprovalPatterns []string `json:"require_approval_patterns,omitempty"`

	// BlockedPatterns lists file patterns that are never allowed
	BlockedPatterns []string `json:"blocked_patterns,omitempty"`

	// TrustedDirectories lists directories where operations are auto-approved
	TrustedDirectories []string `json:"trusted_directories,omitempty"`
}

// DefaultPolicy returns a sensible default approval policy
func DefaultPolicy() *Policy {
	return &Policy{
		Mode: ModeOnRequest,
		AutoApproveTools: []string{
			"READ_FILE",
			"LIST_FILES",
			"GLOB",
			"GREP",
			"TODO_WRITE",
			"DONE",
			"GIT_STATUS",
			"GIT_DIFF",
			"GIT_BRANCH",
		},
		RequireApprovalTools: []string{
			"WRITE_FILE",
			"EDIT",
			"TERMINAL",
			"GIT_COMMIT",
		},
		BlockedTools: []string{},
		AutoApprovePatterns: []string{
			"*.md",
			"*.txt",
			"*.log",
			"*.json",
			"*.yaml",
			"*.yml",
			"*.toml",
		},
		RequireApprovalPatterns: []string{},
		BlockedPatterns: []string{},
		TrustedDirectories: []string{},
	}
}

// YOLOPolicy returns a policy that never requires approval
func YOLOPolicy() *Policy {
	return &Policy{
		Mode:               ModeNever,
		AutoApproveTools:   []string{},
		BlockedTools:       []string{},
		AutoApprovePatterns: []string{},
		BlockedPatterns:    []string{},
	}
}

// CheckApproval determines if a tool invocation requires approval
func (p *Policy) CheckApproval(toolName string, filePath string, command string) ApprovalRequirement {
	// Check mode first
	switch p.Mode {
	case ModeNever:
		return ApprovalRequirement{
			NeedsApproval: false,
			AutoApprove:   true,
		}
	case ModeOnRequest:
		// Check if tool is in auto-approve list
		if p.isAutoApprovedTool(toolName) {
			return ApprovalRequirement{
				NeedsApproval: false,
				AutoApprove:   true,
			}
		}
		// Check if tool is in require-approval list
		if p.isRequireApprovalTool(toolName) {
			return ApprovalRequirement{
				NeedsApproval: true,
				Reason:        fmt.Sprintf("Tool '%s' requires approval", toolName),
			}
		}
		// Default: ask for approval
		return ApprovalRequirement{
			NeedsApproval: true,
			Reason:        fmt.Sprintf("Tool '%s' requires approval", toolName),
		}
	}

	// For ModeUnlessTrusted and ModeGranular, do detailed checks

	// 1. Check if tool is blocked
	if p.isBlockedTool(toolName) {
		return ApprovalRequirement{
			NeedsApproval: false,
			Blocked:       true,
			BlockReason:   fmt.Sprintf("Tool '%s' is blocked by policy", toolName),
		}
	}

	// 2. Check if tool is auto-approved
	if p.isAutoApprovedTool(toolName) {
		return ApprovalRequirement{
			NeedsApproval: false,
			AutoApprove:   true,
		}
	}

	// 3. Check file path patterns
	if filePath != "" {
		// Check blocked patterns
		if p.matchesPattern(filePath, p.BlockedPatterns) {
			return ApprovalRequirement{
				NeedsApproval: false,
				Blocked:       true,
				BlockReason:   fmt.Sprintf("Path '%s' is blocked by policy", filePath),
			}
		}

		// Check auto-approve patterns
		if p.matchesPattern(filePath, p.AutoApprovePatterns) {
			return ApprovalRequirement{
				NeedsApproval: false,
				AutoApprove:   true,
				Reason:        fmt.Sprintf("Path '%s' matches auto-approve pattern", filePath),
			}
		}

		// Check require-approval patterns
		if p.matchesPattern(filePath, p.RequireApprovalPatterns) {
			return ApprovalRequirement{
				NeedsApproval: true,
				Reason:        fmt.Sprintf("Path '%s' requires approval by policy", filePath),
			}
		}

		// Check trusted directories
		if p.isInTrustedDirectory(filePath) {
			return ApprovalRequirement{
				NeedsApproval: false,
				AutoApprove:   true,
				Reason:        fmt.Sprintf("Path '%s' is in a trusted directory", filePath),
			}
		}
	}

	// 4. Check command for TERMINAL tool
	if command != "" {
		if p.isDangerousCommand(command) {
			return ApprovalRequirement{
				NeedsApproval: true,
				Reason:        "Command may be dangerous",
			}
		}
	}

	// 5. Default: require approval for write operations
	if p.isWriteOperation(toolName) {
		return ApprovalRequirement{
			NeedsApproval: true,
			Reason:        fmt.Sprintf("Tool '%s' modifies files", toolName),
		}
	}

	// 6. Read operations are generally safe
	if p.isReadOperation(toolName) {
		return ApprovalRequirement{
			NeedsApproval: false,
			AutoApprove:   true,
		}
	}

	// 7. Default to requiring approval
	return ApprovalRequirement{
		NeedsApproval: true,
		Reason:        fmt.Sprintf("Tool '%s' requires approval", toolName),
	}
}

// Helper functions

func (p *Policy) isAutoApprovedTool(toolName string) bool {
	for _, t := range p.AutoApproveTools {
		if t == toolName {
			return true
		}
	}
	return false
}

func (p *Policy) isRequireApprovalTool(toolName string) bool {
	for _, t := range p.RequireApprovalTools {
		if t == toolName {
			return true
		}
	}
	return false
}

func (p *Policy) isBlockedTool(toolName string) bool {
	for _, t := range p.BlockedTools {
		if t == toolName {
			return true
		}
	}
	return false
}

func (p *Policy) matchesPattern(path string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := filepath.Match(pattern, filepath.Base(path))
		if err == nil && matched {
			return true
		}

		// Also try matching full path
		matched, err = filepath.Match(pattern, path)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func (p *Policy) isInTrustedDirectory(path string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}

	for _, trusted := range p.TrustedDirectories {
		absTrusted, err := filepath.Abs(trusted)
		if err != nil {
			continue
		}

		if strings.HasPrefix(absPath, absTrusted) {
			return true
		}
	}
	return false
}

var dangerousCommands = []regexp.Regexp{
	*regexp.MustCompile(`\brm\s+(-[rf]+\s+)?[/~]`),         // rm on root/home
	*regexp.MustCompile(`\bformat\b`),                       // format command
	*regexp.MustCompile(`\bmkfs\b`),                         // make filesystem
	*regexp.MustCompile(`\bdd\b`),                           // dd command
	*regexp.MustCompile(`\bsudo\s+(rm|mkfs|dd|format)\b`),  // sudo with dangerous commands
	*regexp.MustCompile(`:\(\)\{\s*:\|:\s*&\s*\};:`),       // fork bomb
}

func (p *Policy) isDangerousCommand(command string) bool {
	cmd := strings.TrimSpace(command)
	for _, pattern := range dangerousCommands {
		if pattern.MatchString(cmd) {
			return true
		}
	}
	return false
}

func (p *Policy) isWriteOperation(toolName string) bool {
	writeOps := map[string]bool{
		"WRITE_FILE": true,
		"EDIT":       true,
		"TERMINAL":   true, // Can be write operation
		"GIT_COMMIT": true,
	}
	return writeOps[toolName]
}

func (p *Policy) isReadOperation(toolName string) bool {
	readOps := map[string]bool{
		"READ_FILE":  true,
		"LIST_FILES": true,
		"GLOB":       true,
		"GREP":       true,
		"TODO_WRITE": true, // Metadata only
		"DONE":       true,
		"GIT_STATUS": true,
		"GIT_DIFF":   true,
		"GIT_BRANCH": true,
	}
	return readOps[toolName]
}
