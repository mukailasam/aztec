// Package turn manages conversation turns and the agent loop.
// Inspired by qwen-code's turn management, it handles:
// - Turn lifecycle (start, process, complete)
// - Tool call coordination
// - Response streaming coordination
// - Turn history and replay
package turn

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	ctxpkg "github.com/user/aztec/internal/context"
	"github.com/user/aztec/internal/stream"
)

// Turn represents a single conversation turn
type Turn struct {
	ID        string
	Number    int
	UserInput string
	Status    TurnStatus
	StartedAt time.Time
	EndedAt   time.Time

	// Response data
	Response     string
	Thought      string
	ToolCalls    []ToolCall
	ToolResults  []ToolResult
	TokensUsed   int
	Duration     time.Duration

	// Streaming
	StreamState *stream.StreamState

	// Error handling
	Error error
}

// TurnStatus represents the status of a turn
type TurnStatus int

const (
	TurnPending TurnStatus = iota
	TurnProcessing
	TurnStreaming
	TurnExecutingTool
	TurnComplete
	TurnFailed
)

func (s TurnStatus) String() string {
	switch s {
	case TurnPending:
		return "pending"
	case TurnProcessing:
		return "processing"
	case TurnStreaming:
		return "streaming"
	case TurnExecutingTool:
		return "executing_tool"
	case TurnComplete:
		return "complete"
	case TurnFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// ToolCall represents a tool call in a turn
type ToolCall struct {
	ID        string
	Name      string
	Params    map[string]interface{}
	Status    string // "pending", "success", "error"
	Output    string
	Error     string
	Duration  time.Duration
	Timestamp time.Time
}

// ToolResult represents a tool execution result
type ToolResult struct {
	ToolCallID string
	Success    bool
	Output     string
	Error      string
	Duration   time.Duration
}

// TurnManager manages conversation turns
type TurnManager struct {
	mu sync.RWMutex

	// Configuration
	maxTurns int

	// State
	turns      []*Turn
	currentTurn *Turn
	turnCounter int

	// Context builder
	contextBuilder *ctxpkg.ContextBuilder

	// Callbacks
	onTurnStart   func(*Turn)
	onTurnUpdate  func(*Turn)
	onTurnComplete func(*Turn)
	onToolCall    func(*ToolCall)
	onToolResult  func(*ToolResult)
}

// TurnManagerConfig configures the turn manager
type TurnManagerConfig struct {
	MaxTurns int
}

// DefaultTurnManagerConfig returns default configuration
func DefaultTurnManagerConfig() *TurnManagerConfig {
	return &TurnManagerConfig{
		MaxTurns: 100,
	}
}

// NewTurnManager creates a new turn manager
func NewTurnManager(config *TurnManagerConfig, ctxBuilder *ctxpkg.ContextBuilder) *TurnManager {
	if config == nil {
		config = DefaultTurnManagerConfig()
	}

	return &TurnManager{
		maxTurns:       config.MaxTurns,
		turns:          make([]*Turn, 0),
		contextBuilder: ctxBuilder,
	}
}

// StartTurn begins a new turn
func (tm *TurnManager) StartTurn(userInput string) *Turn {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Check max turns
	if len(tm.turns) >= tm.maxTurns {
		// Remove oldest turn
		tm.turns = tm.turns[1:]
	}

	turn := &Turn{
		ID:          uuid.New().String()[:8],
		Number:      tm.turnCounter + 1,
		UserInput:   userInput,
		Status:      TurnPending,
		StartedAt:   time.Now(),
		StreamState: stream.NewStreamState(),
		ToolCalls:   make([]ToolCall, 0),
		ToolResults: make([]ToolResult, 0),
	}

	tm.currentTurn = turn
	tm.turns = append(tm.turns, turn)
	tm.turnCounter++

	if tm.onTurnStart != nil {
		tm.onTurnStart(turn)
	}

	return turn
}

// GetCurrentTurn returns the current turn
func (tm *TurnManager) GetCurrentTurn() *Turn {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.currentTurn
}

// SetStatus updates the turn status
func (tm *TurnManager) SetStatus(turnID string, status TurnStatus) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return
	}

	turn.Status = status

	if tm.onTurnUpdate != nil {
		tm.onTurnUpdate(turn)
	}
}

// SetThought sets the thought for the current turn
func (tm *TurnManager) SetThought(turnID, thought string) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return
	}

	turn.Thought = thought

	if tm.onTurnUpdate != nil {
		tm.onTurnUpdate(turn)
	}
}

// AddToolCall adds a tool call to the turn
func (tm *TurnManager) AddToolCall(turnID, name string, params map[string]interface{}) string {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return ""
	}

	toolCall := ToolCall{
		ID:        uuid.New().String()[:8],
		Name:      name,
		Params:    params,
		Status:    "pending",
		Timestamp: time.Now(),
	}

	turn.ToolCalls = append(turn.ToolCalls, toolCall)
	turn.Status = TurnExecutingTool

	if tm.onToolCall != nil {
		tm.onToolCall(&toolCall)
	}
	if tm.onTurnUpdate != nil {
		tm.onTurnUpdate(turn)
	}

	return toolCall.ID
}

// SetToolResult sets the result of a tool call
func (tm *TurnManager) SetToolResult(turnID, toolCallID string, success bool, output, errorMsg string, duration time.Duration) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return
	}

	// Find and update tool call
	for i := range turn.ToolCalls {
		if turn.ToolCalls[i].ID == toolCallID {
			turn.ToolCalls[i].Status = map[bool]string{true: "success", false: "error"}[success]
			turn.ToolCalls[i].Output = output
			turn.ToolCalls[i].Error = errorMsg
			turn.ToolCalls[i].Duration = duration
			break
		}
	}

	// Add to results
	turn.ToolResults = append(turn.ToolResults, ToolResult{
		ToolCallID: toolCallID,
		Success:    success,
		Output:     output,
		Error:      errorMsg,
		Duration:   duration,
	})

	if tm.onToolResult != nil {
		tm.onToolResult(&turn.ToolResults[len(turn.ToolResults)-1])
	}
	if tm.onTurnUpdate != nil {
		tm.onTurnUpdate(turn)
	}
}

// CompleteTurn marks the turn as complete
func (tm *TurnManager) CompleteTurn(turnID, response string, tokensUsed int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return
	}

	turn.Response = response
	turn.TokensUsed = tokensUsed
	turn.EndedAt = time.Now()
	turn.Duration = turn.EndedAt.Sub(turn.StartedAt)
	turn.Status = TurnComplete

	// Add to context builder
	if tm.contextBuilder != nil {
		toolCalls := make([]ctxpkg.ToolCallRecord, len(turn.ToolCalls))
		for i, tc := range turn.ToolCalls {
			toolCalls[i] = ctxpkg.ToolCallRecord{
				ID:       tc.ID,
				Name:     tc.Name,
				Params:   tc.Params,
				Duration: tc.Duration,
			}
		}

		toolResults := make([]ctxpkg.ToolResultRecord, len(turn.ToolResults))
		for i, tr := range turn.ToolResults {
			toolResults[i] = ctxpkg.ToolResultRecord{
				ToolCallID: tr.ToolCallID,
				Output:     tr.Output,
				Error:      tr.Error,
				Success:    tr.Success,
			}
		}

		tm.contextBuilder.AddTurn(turn.UserInput, response, toolCalls, toolResults)
	}

	if tm.onTurnComplete != nil {
		tm.onTurnComplete(turn)
	}
}

// FailTurn marks the turn as failed
func (tm *TurnManager) FailTurn(turnID string, err error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	turn := tm.getTurn(turnID)
	if turn == nil {
		return
	}

	turn.Error = err
	turn.EndedAt = time.Now()
	turn.Duration = turn.EndedAt.Sub(turn.StartedAt)
	turn.Status = TurnFailed

	if tm.onTurnComplete != nil {
		tm.onTurnComplete(turn)
	}
}

// GetTurn returns a turn by ID
func (tm *TurnManager) GetTurn(turnID string) *Turn {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.getTurn(turnID)
}

// getTurn returns a turn by ID (no lock)
func (tm *TurnManager) getTurn(turnID string) *Turn {
	for _, turn := range tm.turns {
		if turn.ID == turnID {
			return turn
		}
	}
	return nil
}

// GetTurns returns all turns
func (tm *TurnManager) GetTurns() []*Turn {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	result := make([]*Turn, len(tm.turns))
	copy(result, tm.turns)
	return result
}

// GetRecentTurns returns the N most recent turns
func (tm *TurnManager) GetRecentTurns(count int) []*Turn {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	if count >= len(tm.turns) {
		result := make([]*Turn, len(tm.turns))
		copy(result, tm.turns)
		return result
	}

	start := len(tm.turns) - count
	result := make([]*Turn, count)
	copy(result, tm.turns[start:])
	return result
}

// GetTurnCount returns the number of turns
func (tm *TurnManager) GetTurnCount() int {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return len(tm.turns)
}

// GetTotalTokensUsed returns total tokens used across all turns
func (tm *TurnManager) GetTotalTokensUsed() int {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	total := 0
	for _, turn := range tm.turns {
		total += turn.TokensUsed
	}
	return total
}

// GetTotalDuration returns total time across all turns
func (tm *TurnManager) GetTotalDuration() time.Duration {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	total := time.Duration(0)
	for _, turn := range tm.turns {
		total += turn.Duration
	}
	return total
}

// Clear clears all turns
func (tm *TurnManager) Clear() {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	tm.turns = make([]*Turn, 0)
	tm.currentTurn = nil
	tm.turnCounter = 0
}

// OnTurnStart sets the turn start callback
func (tm *TurnManager) OnTurnStart(fn func(*Turn)) {
	tm.onTurnStart = fn
}

// OnTurnUpdate sets the turn update callback
func (tm *TurnManager) OnTurnUpdate(fn func(*Turn)) {
	tm.onTurnUpdate = fn
}

// OnTurnComplete sets the turn complete callback
func (tm *TurnManager) OnTurnComplete(fn func(*Turn)) {
	tm.onTurnComplete = fn
}

// OnToolCall sets the tool call callback
func (tm *TurnManager) OnToolCall(fn func(*ToolCall)) {
	tm.onToolCall = fn
}

// OnToolResult sets the tool result callback
func (tm *TurnManager) OnToolResult(fn func(*ToolResult)) {
	tm.onToolResult = fn
}

// TurnStats returns statistics about turns
type TurnStats struct {
	TotalTurns      int
	CompleteTurns   int
	FailedTurns     int
	TotalToolCalls  int
	TotalTokens     int
	TotalDuration   time.Duration
	AvgTurnDuration time.Duration
}

// GetStats returns turn statistics
func (tm *TurnManager) GetStats() *TurnStats {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	stats := &TurnStats{
		TotalTurns: len(tm.turns),
	}

	for _, turn := range tm.turns {
		if turn.Status == TurnComplete {
			stats.CompleteTurns++
		} else if turn.Status == TurnFailed {
			stats.FailedTurns++
		}

		stats.TotalToolCalls += len(turn.ToolCalls)
		stats.TotalTokens += turn.TokensUsed
		stats.TotalDuration += turn.Duration
	}

	if stats.TotalTurns > 0 {
		stats.AvgTurnDuration = stats.TotalDuration / time.Duration(stats.TotalTurns)
	}

	return stats
}

// ReplayTurn replays a turn (for debugging/testing)
func (tm *TurnManager) ReplayTurn(turnID string) error {
	tm.mu.RLock()
	turn := tm.getTurn(turnID)
	tm.mu.RUnlock()

	if turn == nil {
		return fmt.Errorf("turn not found: %s", turnID)
	}

	// Create new turn with same input
	newTurn := tm.StartTurn(turn.UserInput)

	// Replay tool calls
	for _, tc := range turn.ToolCalls {
		tm.AddToolCall(newTurn.ID, tc.Name, tc.Params)
	}

	return nil
}

// ExportTurns exports turns to JSON-serializable format
func (tm *TurnManager) ExportTurns() []map[string]interface{} {
	tm.mu.RLock()
	defer tm.mu.RUnlock()

	result := make([]map[string]interface{}, len(tm.turns))

	for i, turn := range tm.turns {
		result[i] = map[string]interface{}{
			"id":          turn.ID,
			"number":      turn.Number,
			"user_input":  turn.UserInput,
			"response":    turn.Response,
			"thought":     turn.Thought,
			"status":      turn.Status.String(),
			"tokens_used": turn.TokensUsed,
			"duration_ms": turn.Duration.Milliseconds(),
			"started_at":  turn.StartedAt.Format(time.RFC3339),
			"tool_calls":  exportToolCalls(turn.ToolCalls),
		}
	}

	return result
}

func exportToolCalls(calls []ToolCall) []map[string]interface{} {
	result := make([]map[string]interface{}, len(calls))
	for i, tc := range calls {
		result[i] = map[string]interface{}{
			"id":       tc.ID,
			"name":     tc.Name,
			"params":   tc.Params,
			"status":   tc.Status,
			"output":   tc.Output,
			"error":    tc.Error,
			"duration": tc.Duration.Milliseconds(),
		}
	}
	return result
}
