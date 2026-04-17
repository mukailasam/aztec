// Package hooks provides a hook system for tool execution lifecycle events.
// Inspired by codex's hook architecture for pre/post tool execution callbacks.
package hooks

import (
	"context"
	"sync"
)

// HookEvent represents different lifecycle events
type HookEvent string

const (
	// EventSessionStart - Called when a session begins
	EventSessionStart HookEvent = "session_start"

	// EventUserPromptSubmit - Called when user submits a prompt
	EventUserPromptSubmit HookEvent = "user_prompt_submit"

	// EventPreToolUse - Called before a tool is executed
	EventPreToolUse HookEvent = "pre_tool_use"

	// EventPostToolUse - Called after a tool is executed
	EventPostToolUse HookEvent = "post_tool_use"

	// EventTurnComplete - Called when a turn is complete
	EventTurnComplete HookEvent = "turn_complete"

	// EventSessionEnd - Called when a session ends
	EventSessionEnd HookEvent = "session_end"
)

// HookContext provides context for hook execution
type HookContext struct {
	SessionID   string
	TurnID      int
	Workspace   string
	UserPrompt  string
	ToolName    string
	ToolParams  map[string]any
	ToolResult  *HookToolResult
}

// HookToolResult contains tool execution results for hooks
type HookToolResult struct {
	Success bool
	Content string
	Error   string
}

// Hook is a function that handles a hook event
type Hook func(ctx context.Context, hc *HookContext) error

// HookManager manages hook registration and execution
type HookManager struct {
	mu     sync.RWMutex
	hooks  map[HookEvent][]Hook
	enabled bool
}

// NewHookManager creates a new hook manager
func NewHookManager() *HookManager {
	return &HookManager{
		hooks:   make(map[HookEvent][]Hook),
		enabled: true,
	}
}

// Enable enables hook execution
func (hm *HookManager) Enable() {
	hm.enabled = true
}

// Disable disables hook execution
func (hm *HookManager) Disable() {
	hm.enabled = false
}

// Register adds a hook for a specific event
func (hm *HookManager) Register(event HookEvent, hook Hook) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	hm.hooks[event] = append(hm.hooks[event], hook)
}

// Unregister removes all hooks for a specific event
func (hm *HookManager) Unregister(event HookEvent) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	delete(hm.hooks, event)
}

// Clear removes all hooks
func (hm *HookManager) Clear() {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	hm.hooks = make(map[HookEvent][]Hook)
}

// Execute runs all hooks for a specific event
func (hm *HookManager) Execute(ctx context.Context, event HookEvent, hc *HookContext) error {
	hm.mu.RLock()
	hooks := hm.hooks[event]
	hm.mu.RUnlock()

	if !hm.enabled || len(hooks) == 0 {
		return nil
	}

	// Execute hooks in order, stop on first error
	for _, hook := range hooks {
		if err := hook(ctx, hc); err != nil {
			return err
		}
	}

	return nil
}

// ExecuteWithResult runs hooks and can modify the context based on hook results
func (hm *HookManager) ExecuteWithResult(ctx context.Context, event HookEvent, hc *HookContext) (*HookContext, error) {
	hm.mu.RLock()
	hooks := hm.hooks[event]
	hm.mu.RUnlock()

	if !hm.enabled || len(hooks) == 0 {
		return hc, nil
	}

	// Execute hooks in order, stop on first error
	for _, hook := range hooks {
		if err := hook(ctx, hc); err != nil {
			return hc, err
		}
	}

	return hc, nil
}

// Builtin hooks

// LoggingHook returns a hook that logs hook events
func LoggingHook(logger func(string, ...any)) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		logger("[HOOK] Event: %s, Tool: %s", hc.ToolName, hc.ToolName)
		return nil
	}
}

// ValidationHook returns a hook that validates tool parameters
func ValidationHook(validator func(toolName string, params map[string]any) error) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		if hc.ToolName != "" && hc.ToolParams != nil {
			return validator(hc.ToolName, hc.ToolParams)
		}
		return nil
	}
}

// MetricsHook returns a hook that collects metrics
func MetricsHook(recorder func(event HookEvent, durationMs int64)) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		// In a real implementation, we'd measure execution time
		recorder(EventPreToolUse, 0)
		return nil
	}
}

// BlockToolHook returns a hook that blocks specific tools
func BlockToolHook(blockedTools ...string) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		for _, tool := range blockedTools {
			if hc.ToolName == tool {
				return &BlockError{ToolName: tool, Reason: "Tool is blocked by policy"}
			}
		}
		return nil
	}
}

// BlockError represents an error when a tool is blocked
type BlockError struct {
	ToolName string
	Reason   string
}

func (e *BlockError) Error() string {
	return e.Reason
}

// ModifyParamsHook returns a hook that can modify tool parameters
func ModifyParamsHook(modifier func(toolName string, params map[string]any) map[string]any) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		if hc.ToolName != "" && hc.ToolParams != nil {
			hc.ToolParams = modifier(hc.ToolName, hc.ToolParams)
		}
		return nil
	}
}

// AuditHook returns a hook that audits tool execution to a file or service
func AuditHook(auditor func(sessionID, toolName string, params map[string]any, result *HookToolResult)) Hook {
	return func(ctx context.Context, hc *HookContext) error {
		auditor(hc.SessionID, hc.ToolName, hc.ToolParams, hc.ToolResult)
		return nil
	}
}
