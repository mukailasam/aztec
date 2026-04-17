// Package stream provides streaming state machine for LLM responses.
// Inspired by qwen-code's streaming pattern, it handles:
// - Explicit streaming states (Idle/Connecting/Streaming/Complete/Error)
// - Thought/reasoning display during streaming
// - Tool call interleaving
// - Chunk accumulation
package stream

import (
	"strings"
	"sync"
	"time"
)

// StreamingState represents the current state of the streaming process
type StreamingState int

const (
	StateIdle StreamingState = iota
	StateConnecting
	StateStreaming
	StateThought
	StateToolCall
	StateComplete
	StateError
)

// String returns the string representation of the state
func (s StreamingState) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateConnecting:
		return "connecting"
	case StateStreaming:
		return "streaming"
	case StateThought:
		return "thought"
	case StateToolCall:
		return "tool_call"
	case StateComplete:
		return "complete"
	case StateError:
		return "error"
	default:
		return "unknown"
	}
}

// StreamEventType represents the type of streaming event
type StreamEventType int

const (
	EventContent StreamEventType = iota
	EventThought
	EventToolCall
	EventToolResult
	EventError
	EventDone
)

// StreamEvent represents a single streaming event
type StreamEvent struct {
	Type      StreamEventType
	Data      interface{}
	Timestamp time.Time
	Metadata  interface{}
}

// ThoughtSummary represents the agent's reasoning
type ThoughtSummary struct {
	Content   string
	UpdatedAt time.Time
	Complete  bool
}

// ToolCallInfo represents a tool call during streaming
type ToolCallInfo struct {
	ID       string
	Name     string
	Params   string // JSON string, accumulated during streaming
	Complete bool
}

// StreamState holds the complete streaming state
type StreamState struct {
	mu sync.RWMutex

	// Current state
	state StreamingState

	// Content accumulation
	contentBuilder strings.Builder
	contentChunks  []string

	// Thought tracking
	thought *ThoughtSummary

	// Tool call tracking
	toolCalls []*ToolCallInfo
	currentToolCall *ToolCallInfo

	// Error tracking
	lastError error

	// Timing
	startTime   time.Time
	lastEventAt time.Time

	// Token tracking
	promptTokens     int
	completionTokens int

	// Callbacks
	onStateChange func(StreamingState)
	onChunk       func(string)
	onThought     func(string)
	onToolCall    func(*ToolCallInfo)
	onComplete    func(string, *UsageInfo)
	onError       func(error)
}

// UsageInfo tracks token usage
type UsageInfo struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// NewStreamState creates a new streaming state machine
func NewStreamState() *StreamState {
	return &StreamState{
		state:       StateIdle,
		thought:     &ThoughtSummary{},
		toolCalls:   make([]*ToolCallInfo, 0),
		startTime:   time.Now(),
		lastEventAt: time.Now(),
	}
}

// SetState changes the streaming state
func (s *StreamState) SetState(state StreamingState) {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldState := s.state
	s.state = state
	s.lastEventAt = time.Now()

	if s.onStateChange != nil && oldState != state {
		s.onStateChange(state)
	}
}

// GetState returns the current state
func (s *StreamState) GetState() StreamingState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
}

// OnStateChange sets the state change callback
func (s *StreamState) OnStateChange(fn func(StreamingState)) {
	s.onStateChange = fn
}

// OnChunk sets the chunk callback
func (s *StreamState) OnChunk(fn func(string)) {
	s.onChunk = fn
}

// OnThought sets the thought callback
func (s *StreamState) OnThought(fn func(string)) {
	s.onThought = fn
}

// OnToolCall sets the tool call callback
func (s *StreamState) OnToolCall(fn func(*ToolCallInfo)) {
	s.onToolCall = fn
}

// OnComplete sets the completion callback
func (s *StreamState) OnComplete(fn func(string, *UsageInfo)) {
	s.onComplete = fn
}

// OnError sets the error callback
func (s *StreamState) OnError(fn func(error)) {
	s.onError = fn
}

// Start begins the streaming session
func (s *StreamState) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateConnecting
	s.startTime = time.Now()
	s.lastEventAt = time.Now()
	s.contentBuilder.Reset()
	s.contentChunks = make([]string, 0)
	s.thought = &ThoughtSummary{}
	s.toolCalls = make([]*ToolCallInfo, 0)
	s.currentToolCall = nil
	s.lastError = nil
}

// ProcessChunk handles a content chunk from the stream
func (s *StreamState) ProcessChunk(chunk string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.state == StateConnecting {
		s.state = StateStreaming
	}

	s.contentBuilder.WriteString(chunk)
	s.contentChunks = append(s.contentChunks, chunk)
	s.lastEventAt = time.Now()

	if s.onChunk != nil {
		s.onChunk(chunk)
	}
}

// ProcessThought handles a thought/reasoning chunk
func (s *StreamState) ProcessThought(content string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateThought
	s.thought.Content += content
	s.thought.UpdatedAt = time.Now()
	s.lastEventAt = time.Now()

	if s.onThought != nil {
		s.onThought(content)
	}
}

// SetThoughtComplete marks the thought as complete
func (s *StreamState) SetThoughtComplete() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.thought.Complete = true
	if s.state == StateThought {
		s.state = StateStreaming
	}
}

// StartToolCall begins a new tool call
func (s *StreamState) StartToolCall(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateToolCall
	s.currentToolCall = &ToolCallInfo{
		ID:       id,
		Name:     name,
		Params:   "",
		Complete: false,
	}
	s.toolCalls = append(s.toolCalls, s.currentToolCall)
	s.lastEventAt = time.Now()
}

// ProcessToolCallParams handles tool call parameter chunks
func (s *StreamState) ProcessToolCallParams(params string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentToolCall != nil {
		s.currentToolCall.Params += params
		if s.onToolCall != nil {
			s.onToolCall(s.currentToolCall)
		}
	}
	s.lastEventAt = time.Now()
}

// CompleteToolCall marks the current tool call as complete
func (s *StreamState) CompleteToolCall() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.currentToolCall != nil {
		s.currentToolCall.Complete = true
		if s.onToolCall != nil {
			s.onToolCall(s.currentToolCall)
		}
		s.currentToolCall = nil
	}
	s.state = StateStreaming
	s.lastEventAt = time.Now()
}

// Complete marks the streaming session as complete
func (s *StreamState) Complete(promptTokens, completionTokens int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateComplete
	s.promptTokens = promptTokens
	s.completionTokens = completionTokens
	s.lastEventAt = time.Now()

	if s.onComplete != nil {
		s.onComplete(s.contentBuilder.String(), &UsageInfo{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      promptTokens + completionTokens,
		})
	}
}

// Error marks the streaming session as failed
func (s *StreamState) Error(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateError
	s.lastError = err
	s.lastEventAt = time.Now()

	if s.onError != nil {
		s.onError(err)
	}
}

// GetContent returns the accumulated content
func (s *StreamState) GetContent() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.contentBuilder.String()
}

// GetContentChunks returns all content chunks
func (s *StreamState) GetContentChunks() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]string, len(s.contentChunks))
	copy(result, s.contentChunks)
	return result
}

// GetThought returns the current thought
func (s *StreamState) GetThought() *ThoughtSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.thought == nil {
		return nil
	}

	return &ThoughtSummary{
		Content:   s.thought.Content,
		UpdatedAt: s.thought.UpdatedAt,
		Complete:  s.thought.Complete,
	}
}

// GetToolCalls returns all tool calls
func (s *StreamState) GetToolCalls() []*ToolCallInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*ToolCallInfo, len(s.toolCalls))
	copy(result, s.toolCalls)
	return result
}

// GetLastEventTime returns the time of the last event
func (s *StreamState) GetLastEventTime() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastEventAt
}

// GetDuration returns the streaming duration
func (s *StreamState) GetDuration() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.state == StateIdle {
		return 0
	}

	endTime := time.Now()
	if s.state == StateComplete || s.state == StateError {
		endTime = s.lastEventAt
	}

	return endTime.Sub(s.startTime)
}

// GetError returns the last error
func (s *StreamState) GetError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastError
}

// GetUsageInfo returns token usage information
func (s *StreamState) GetUsageInfo() *UsageInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return &UsageInfo{
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		TotalTokens:      s.promptTokens + s.completionTokens,
	}
}

// IsComplete returns true if streaming is complete
func (s *StreamState) IsComplete() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == StateComplete
}

// IsError returns true if streaming failed
func (s *StreamState) IsError() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == StateError
}

// IsActive returns true if streaming is in progress
func (s *StreamState) IsActive() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state == StateStreaming || s.state == StateThought || s.state == StateToolCall || s.state == StateConnecting
}

// Reset resets the streaming state
func (s *StreamState) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state = StateIdle
	s.contentBuilder.Reset()
	s.contentChunks = make([]string, 0)
	s.thought = &ThoughtSummary{}
	s.toolCalls = make([]*ToolCallInfo, 0)
	s.currentToolCall = nil
	s.lastError = nil
	s.promptTokens = 0
	s.completionTokens = 0
}

// StreamStats returns statistics about the streaming session
type StreamStats struct {
	State            StreamingState
	Duration         time.Duration
	ContentLength    int
	ChunkCount       int
	ThoughtLength    int
	ToolCallCount    int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	LastError        string
}

// GetStats returns streaming statistics
func (s *StreamState) GetStats() *StreamStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	lastError := ""
	if s.lastError != nil {
		lastError = s.lastError.Error()
	}

	return &StreamStats{
		State:            s.state,
		Duration:         s.GetDuration(),
		ContentLength:    s.contentBuilder.Len(),
		ChunkCount:       len(s.contentChunks),
		ThoughtLength:    len(s.thought.Content),
		ToolCallCount:    len(s.toolCalls),
		PromptTokens:     s.promptTokens,
		CompletionTokens: s.completionTokens,
		TotalTokens:      s.promptTokens + s.completionTokens,
		LastError:        lastError,
	}
}

// StreamHandler provides a higher-level interface for handling streams
type StreamHandler struct {
	state *StreamState
}

// NewStreamHandler creates a new stream handler
func NewStreamHandler() *StreamHandler {
	return &StreamHandler{
		state: NewStreamState(),
	}
}

// GetState returns the underlying stream state
func (h *StreamHandler) GetState() *StreamState {
	return h.state
}

// ProcessStream processes a stream of events
func (h *StreamHandler) ProcessStream(events <-chan StreamEvent) <-chan error {
	errCh := make(chan error, 1)

	go func() {
		defer close(errCh)

		h.state.Start()

		for event := range events {
			switch event.Type {
			case EventContent:
				if chunk, ok := event.Data.(string); ok {
					h.state.ProcessChunk(chunk)
				}

			case EventThought:
				if thought, ok := event.Data.(string); ok {
					h.state.ProcessThought(thought)
				}

			case EventToolCall:
				if metadata, ok := event.Metadata.(map[string]interface{}); ok {
					if name, ok := metadata["name"].(string); ok {
						id, _ := metadata["id"].(string)
						h.state.StartToolCall(id, name)
					}
				}
				if params, ok := event.Data.(string); ok {
					h.state.ProcessToolCallParams(params)
				}

			case EventToolResult:
				h.state.CompleteToolCall()

			case EventDone:
				var promptTokens, completionTokens int
				if metadata, ok := event.Metadata.(map[string]interface{}); ok {
					if pt, ok := metadata["prompt_tokens"].(int); ok {
						promptTokens = pt
					}
					if ct, ok := metadata["completion_tokens"].(int); ok {
						completionTokens = ct
					}
				}
				h.state.Complete(promptTokens, completionTokens)
				return

			case EventError:
				if err, ok := event.Data.(error); ok {
					h.state.Error(err)
					errCh <- err
					return
				}
			}
		}
	}()

	return errCh
}
