// Package toolbase provides base types for the tool system.
// This package exists to avoid circular dependencies between tool, permission, and hook packages.
package toolbase

import "time"

// PermissionLevel determines how tool execution is approved
type PermissionLevel int

const (
	// PermissionAllow - Auto-execute without confirmation
	PermissionAllow PermissionLevel = iota

	// PermissionAsk - Require user confirmation
	PermissionAsk

	// PermissionDeny - Block execution
	PermissionDeny
)

func (p PermissionLevel) String() string {
	switch p {
	case PermissionAllow:
		return "allow"
	case PermissionAsk:
		return "ask"
	case PermissionDeny:
		return "deny"
	default:
		return "unknown"
	}
}

// ToolResult represents the result of tool execution
type ToolResult struct {
	Success  bool                   `json:"success"`
	Output   string                 `json:"output,omitempty"`
	Error    string                 `json:"error,omitempty"`
	Data     map[string]interface{} `json:"data,omitempty"`
	Duration time.Duration          `json:"duration"`
}
