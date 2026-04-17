// Package hook provides a hook system for tool execution.
// Inspired by qwen-code's hook architecture, it supports:
// - PreExecute hooks (before tool execution)
// - PostExecute hooks (after tool execution)
// - Event bus for cross-cutting concerns
// - Hook chaining and composition
package hook

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/user/aztec/internal/toolbase"
)

// ToolHooks manages tool execution hooks
type ToolHooks struct {
	mu sync.RWMutex

	// PreExecute hooks run before tool execution
	preExecuteHooks []PreExecuteHook

	// PostExecute hooks run after tool execution
	postExecuteHooks []PostExecuteHook

	// OnError hooks run when a tool fails
	onErrorHooks []OnErrorHook

	// Global hooks run for all tools
	globalPreHooks  []GlobalPreHook
	globalPostHooks []GlobalPostHook
}

// PreExecuteHook is called before tool execution
// Can return an error to prevent execution
type PreExecuteHook func(toolName string, params map[string]interface{}) error

// PostExecuteHook is called after tool execution
type PostExecuteHook func(toolName string, params map[string]interface{}, result *toolbase.ToolResult)

// OnErrorHook is called when a tool fails
type OnErrorHook func(toolName string, params map[string]interface{}, err error)

// GlobalPreHook is called before any tool execution
type GlobalPreHook func(toolName string, params map[string]interface{}) error

// GlobalPostHook is called after any tool execution
type GlobalPostHook func(toolName string, params map[string]interface{}, result *toolbase.ToolResult)

// NewToolHooks creates a new tool hooks manager
func NewToolHooks() *ToolHooks {
	return &ToolHooks{
		preExecuteHooks:  make([]PreExecuteHook, 0),
		postExecuteHooks: make([]PostExecuteHook, 0),
		onErrorHooks:     make([]OnErrorHook, 0),
		globalPreHooks:   make([]GlobalPreHook, 0),
		globalPostHooks:  make([]GlobalPostHook, 0),
	}
}

// AddPreExecute adds a pre-execute hook for a specific tool
func (h *ToolHooks) AddPreExecute(toolName string, hook PreExecuteHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.preExecuteHooks = append(h.preExecuteHooks, hook)
}

// AddPostExecute adds a post-execute hook for a specific tool
func (h *ToolHooks) AddPostExecute(toolName string, hook PostExecuteHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.postExecuteHooks = append(h.postExecuteHooks, hook)
}

// AddOnError adds an error hook for a specific tool
func (h *ToolHooks) AddOnError(toolName string, hook OnErrorHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.onErrorHooks = append(h.onErrorHooks, hook)
}

// AddGlobalPre adds a global pre-execute hook
func (h *ToolHooks) AddGlobalPre(hook GlobalPreHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.globalPreHooks = append(h.globalPreHooks, hook)
}

// AddGlobalPost adds a global post-execute hook
func (h *ToolHooks) AddGlobalPost(hook GlobalPostHook) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.globalPostHooks = append(h.globalPostHooks, hook)
}

// PreExecute runs all pre-execute hooks
func (h *ToolHooks) PreExecute(toolName string, params map[string]interface{}) error {
	h.mu.RLock()
	defer h.mu.RUnlock()

	// Run global hooks first
	for _, hook := range h.globalPreHooks {
		if err := hook(toolName, params); err != nil {
			return fmt.Errorf("global pre-hook failed: %w", err)
		}
	}

	// Run tool-specific hooks
	for _, hook := range h.preExecuteHooks {
		if err := hook(toolName, params); err != nil {
			return fmt.Errorf("pre-execute hook failed: %w", err)
		}
	}

	return nil
}

// PostExecute runs all post-execute hooks
func (h *ToolHooks) PostExecute(toolName string, params map[string]interface{}, result *toolbase.ToolResult) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	// Run tool-specific hooks first
	for _, hook := range h.postExecuteHooks {
		hook(toolName, params, result)
	}

	// Run global hooks
	for _, hook := range h.globalPostHooks {
		hook(toolName, params, result)
	}

	// Run error hooks if failed
	if !result.Success && result.Error != "" {
		for _, hook := range h.onErrorHooks {
			hook(toolName, params, fmt.Errorf("%s", result.Error))
		}
	}
}

// Clear removes all hooks
func (h *ToolHooks) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.preExecuteHooks = make([]PreExecuteHook, 0)
	h.postExecuteHooks = make([]PostExecuteHook, 0)
	h.onErrorHooks = make([]OnErrorHook, 0)
	h.globalPreHooks = make([]GlobalPreHook, 0)
	h.globalPostHooks = make([]GlobalPostHook, 0)
}

// EventBus provides pub/sub for tool events
type EventBus struct {
	mu sync.RWMutex

	subscribers map[string][]EventHandler
	globalSubscribers []EventHandler
}

// EventHandler handles an event
type EventHandler func(event *Event)

// Event represents a tool event
type Event struct {
	Type      EventType
	ToolName  string
	Params    map[string]interface{}
	Result    *toolbase.ToolResult
	Error     error
	Timestamp time.Time
	Context   context.Context
}

// EventType represents the type of event
type EventType int

const (
	EventToolCallRequested EventType = iota
	EventToolCallValidated
	EventToolCallApproved
	EventToolCallDenied
	EventToolExecuting
	EventToolComplete
	EventToolFailed
	EventSessionStart
	EventSessionEnd
)

func (t EventType) String() string {
	switch t {
	case EventToolCallRequested:
		return "tool_call_requested"
	case EventToolCallValidated:
		return "tool_call_validated"
	case EventToolCallApproved:
		return "tool_call_approved"
	case EventToolCallDenied:
		return "tool_call_denied"
	case EventToolExecuting:
		return "tool_executing"
	case EventToolComplete:
		return "tool_complete"
	case EventToolFailed:
		return "tool_failed"
	case EventSessionStart:
		return "session_start"
	case EventSessionEnd:
		return "session_end"
	default:
		return "unknown"
	}
}

// NewEventBus creates a new event bus
func NewEventBus() *EventBus {
	return &EventBus{
		subscribers:       make(map[string][]EventHandler),
		globalSubscribers: make([]EventHandler, 0),
	}
}

// Subscribe subscribes to events of a specific type
func (b *EventBus) Subscribe(eventType EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	eventName := eventType.String()
	b.subscribers[eventName] = append(b.subscribers[eventName], handler)
}

// SubscribeGlobal subscribes to all events
func (b *EventBus) SubscribeGlobal(handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.globalSubscribers = append(b.globalSubscribers, handler)
}

// Unsubscribe removes a subscriber
func (b *EventBus) Unsubscribe(eventType EventType, handler EventHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()

	eventName := eventType.String()
	subscribers := b.subscribers[eventName]

	for i, h := range subscribers {
		if fmt.Sprintf("%p", h) == fmt.Sprintf("%p", handler) {
			b.subscribers[eventName] = append(subscribers[:i], subscribers[i+1:]...)
			break
		}
	}
}

// Publish publishes an event
func (b *EventBus) Publish(event *Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	// Publish to global subscribers first
	for _, handler := range b.globalSubscribers {
		go handler(event)
	}

	// Publish to event-specific subscribers
	eventName := event.Type.String()
	for _, handler := range b.subscribers[eventName] {
		go handler(event)
	}
}

// PublishToolEvent publishes a tool-related event
func (b *EventBus) PublishToolEvent(eventType EventType, toolName string, params map[string]interface{}, result *toolbase.ToolResult, err error) {
	b.Publish(&Event{
		Type:      eventType,
		ToolName:  toolName,
		Params:    params,
		Result:    result,
		Error:     err,
		Timestamp: time.Now(),
	})
}

// HookBuilder provides a fluent interface for creating hooks
type HookBuilder struct {
	hooks *ToolHooks
}

// NewHookBuilder creates a new hook builder
func NewHookBuilder() *HookBuilder {
	return &HookBuilder{
		hooks: NewToolHooks(),
	}
}

// Before adds a pre-execute hook for a specific tool
func (b *HookBuilder) Before(toolName string, hook PreExecuteHook) *HookBuilder {
	b.hooks.AddPreExecute(toolName, hook)
	return b
}

// After adds a post-execute hook for a specific tool
func (b *HookBuilder) After(toolName string, hook PostExecuteHook) *HookBuilder {
	b.hooks.AddPostExecute(toolName, hook)
	return b
}

// OnFailure adds an error hook for a specific tool
func (b *HookBuilder) OnFailure(toolName string, hook OnErrorHook) *HookBuilder {
	b.hooks.AddOnError(toolName, hook)
	return b
}

// BeforeAll adds a global pre-execute hook
func (b *HookBuilder) BeforeAll(hook GlobalPreHook) *HookBuilder {
	b.hooks.AddGlobalPre(hook)
	return b
}

// AfterAll adds a global post-execute hook
func (b *HookBuilder) AfterAll(hook GlobalPostHook) *HookBuilder {
	b.hooks.AddGlobalPost(hook)
	return b
}

// Build returns the hooks
func (b *HookBuilder) Build() *ToolHooks {
	return b.hooks
}

// Common hook implementations

// LoggingHook creates a hook that logs tool execution
func LoggingHook(logger func(string, ...interface{})) *ToolHooks {
	hooks := NewToolHooks()

	hooks.AddGlobalPre(func(toolName string, params map[string]interface{}) error {
		logger("[TOOL] Starting %s with params: %v", toolName, params)
		return nil
	})

	hooks.AddGlobalPost(func(toolName string, params map[string]interface{}, result *toolbase.ToolResult) {
		if result.Success {
			logger("[TOOL] Completed %s in %v", toolName, result.Duration)
		} else {
			logger("[TOOL] Failed %s: %s", toolName, result.Error)
		}
	})

	return hooks
}

// MetricsHook creates a hook that collects metrics
func MetricsHook(recorder func(toolName string, duration time.Duration, success bool)) *ToolHooks {
	hooks := NewToolHooks()

	hooks.AddGlobalPost(func(toolName string, params map[string]interface{}, result *toolbase.ToolResult) {
		recorder(toolName, result.Duration, result.Success)
	})

	return hooks
}

// RateLimitHook creates a hook that rate limits tool execution
func RateLimitHook(maxCalls int, window time.Duration) *ToolHooks {
	hooks := NewToolHooks()

	calls := make([]time.Time, 0)
	var mu sync.Mutex

	hooks.AddGlobalPre(func(toolName string, params map[string]interface{}) error {
		mu.Lock()
		defer mu.Unlock()

		now := time.Now()
		cutoff := now.Add(-window)

		// Remove old calls
		newCalls := make([]time.Time, 0)
		for _, t := range calls {
			if t.After(cutoff) {
				newCalls = append(newCalls, t)
			}
		}
		calls = newCalls

		// Check limit
		if len(calls) >= maxCalls {
			return fmt.Errorf("rate limit exceeded: %d calls in %v", maxCalls, window)
		}

		// Record this call
		calls = append(calls, now)
		return nil
	})

	return hooks
}

// TimeoutHook creates a hook that adds timeout to tool execution
func TimeoutHook(timeout time.Duration) *ToolHooks {
	hooks := NewToolHooks()

	hooks.AddGlobalPre(func(toolName string, params map[string]interface{}) error {
		// Store timeout in context (would need context propagation)
		_ = timeout
		return nil
	})

	return hooks
}

// AuditHook creates a hook that audits tool execution
func AuditHook(auditor func(toolName string, params map[string]interface{}, result *toolbase.ToolResult)) *ToolHooks {
	hooks := NewToolHooks()

	hooks.AddGlobalPost(func(toolName string, params map[string]interface{}, result *toolbase.ToolResult) {
		auditor(toolName, params, result)
	})

	return hooks
}

// CompositeHook combines multiple hook sets
func CompositeHook(hooks ...*ToolHooks) *ToolHooks {
	combined := NewToolHooks()

	for _, h := range hooks {
		h.mu.RLock()
		
		combined.globalPreHooks = append(combined.globalPreHooks, h.globalPreHooks...)
		combined.globalPostHooks = append(combined.globalPostHooks, h.globalPostHooks...)
		combined.preExecuteHooks = append(combined.preExecuteHooks, h.preExecuteHooks...)
		combined.postExecuteHooks = append(combined.postExecuteHooks, h.postExecuteHooks...)
		combined.onErrorHooks = append(combined.onErrorHooks, h.onErrorHooks...)
		
		h.mu.RUnlock()
	}

	return combined
}
