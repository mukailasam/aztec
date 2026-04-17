// Package stream provides streaming output management for tool execution.
package stream

import (
	"context"
	"sync"
	"time"

	"github.com/user/aztec/internal/tool"
)

// OutputManager manages streaming output from tools
type OutputManager struct {
	mu          sync.RWMutex
	outputChans map[string]chan tool.ToolOutputEvent
	subscribers map[string][]func(tool.ToolOutputEvent)
}

// NewOutputManager creates a new output manager
func NewOutputManager() *OutputManager {
	return &OutputManager{
		outputChans:  make(map[string]chan tool.ToolOutputEvent),
		subscribers:  make(map[string][]func(tool.ToolOutputEvent)),
	}
}

// CreateStream creates a new output stream for a tool call
func (m *OutputManager) CreateStream(toolCallID string) chan tool.ToolOutputEvent {
	m.mu.Lock()
	defer m.mu.Unlock()

	ch := make(chan tool.ToolOutputEvent, 100) // Buffer 100 events
	m.outputChans[toolCallID] = ch
	return ch
}

// Subscribe subscribes to output events for a tool call
func (m *OutputManager) Subscribe(toolCallID string, callback func(tool.ToolOutputEvent)) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.subscribers[toolCallID] = append(m.subscribers[toolCallID], callback)
}

// Unsubscribe removes a subscription
// Note: In Go, functions can't be compared directly, so we clear all subscriptions
func (m *OutputManager) Unsubscribe(toolCallID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.subscribers, toolCallID)
}

// CloseStream closes an output stream
func (m *OutputManager) CloseStream(toolCallID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if ch, ok := m.outputChans[toolCallID]; ok {
		close(ch)
		delete(m.outputChans, toolCallID)
	}
}

// Broadcast sends an event to all subscribers
func (m *OutputManager) Broadcast(toolCallID string, event tool.ToolOutputEvent) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, cb := range m.subscribers[toolCallID] {
		cb(event)
	}
}

// StreamOutput represents a streaming output session
type StreamOutput struct {
	ToolCallID string
	Stdout     string
	Stderr     string
	Events     []tool.ToolOutputEvent
	mu         sync.Mutex
}

// NewStreamOutput creates a new stream output
func NewStreamOutput(toolCallID string) *StreamOutput {
	return &StreamOutput{
		ToolCallID: toolCallID,
		Events:     make([]tool.ToolOutputEvent, 0),
	}
}

// Process processes output events from a channel
func (s *StreamOutput) Process(ctx context.Context, ch <-chan tool.ToolOutputEvent) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				return
			}
			s.mu.Lock()
			s.Events = append(s.Events, event)
			switch event.Type {
			case tool.OutputStdout:
				s.Stdout += event.Content
			case tool.OutputStderr:
				s.Stderr += event.Content
			}
			s.mu.Unlock()
		}
	}
}

// GetOutput returns the current output
func (s *StreamOutput) GetOutput() (stdout, stderr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Stdout, s.Stderr
}

// GetEvents returns all events
func (s *StreamOutput) GetEvents() []tool.ToolOutputEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Events
}

// Helper function to create output event
func NewOutputEvent(eventType tool.OutputType, content string) tool.ToolOutputEvent {
	return tool.ToolOutputEvent{
		Type:      eventType,
		Content:   content,
		Timestamp: time.Now(),
	}
}

// StdoutEvent creates a stdout event
func StdoutEvent(content string) tool.ToolOutputEvent {
	return NewOutputEvent(tool.OutputStdout, content)
}

// StderrEvent creates a stderr event
func StderrEvent(content string) tool.ToolOutputEvent {
	return NewOutputEvent(tool.OutputStderr, content)
}

// ProgressEvent creates a progress event
func ProgressEvent(content string) tool.ToolOutputEvent {
	return NewOutputEvent(tool.OutputProgress, content)
}
