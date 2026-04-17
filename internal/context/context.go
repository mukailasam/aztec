// Package context provides context building and compression for LLM conversations.
// Inspired by qwen-code's context management, it handles:
// - Building conversation context with project structure
// - Automatic compression when approaching token limits
// - Token counting and estimation
// - History pruning with summary injection
package context

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Message represents a conversation message
type Message struct {
	Role      string    `json:"role"` // "user", "assistant", "system"
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	Tokens    int       `json:"tokens,omitempty"`
}

// ConversationTurn represents a complete turn (user + assistant)
type ConversationTurn struct {
	UserMessage      *Message
	AssistantMessage *Message
	ToolCalls        []ToolCallRecord
	ToolResults      []ToolResultRecord
	Tokens           int
}

// ToolCallRecord records a tool call
type ToolCallRecord struct {
	ID       string
	Name     string
	Params   map[string]interface{}
	Duration time.Duration
}

// ToolResultRecord records a tool result
type ToolResultRecord struct {
	ToolCallID string
	Output     string
	Error      string
	Success    bool
}

// ContextBuilder builds conversation context for the LLM
type ContextBuilder struct {
	mu sync.RWMutex

	// Configuration
	systemPrompt      string
	workspace         string
	maxContextTokens  int
	compressionThreshold int
	preserveRecentTurns int

	// Conversation history
	messages   []Message
	turns      []ConversationTurn
	tokenCount int

	// Project context
	projectStructure string
	activeFiles      map[string]string // path -> content preview

	// Compression
	compressedSummary string
	compressedAt      time.Time
}

// ContextBuilderConfig configures the context builder
type ContextBuilderConfig struct {
	SystemPrompt       string
	Workspace          string
	MaxContextTokens   int // Maximum tokens before compression
	CompressionThreshold int // Start compressing at this percentage
	PreserveRecentTurns int // Number of recent turns to keep uncompressed
}

// DefaultConfig returns default configuration
func DefaultConfig() *ContextBuilderConfig {
	return &ContextBuilderConfig{
		SystemPrompt:       DefaultSystemPrompt(),
		Workspace:          "",
		MaxContextTokens:   8000, // Leave room for response
		CompressionThreshold: 80,  // Compress at 80% capacity
		PreserveRecentTurns: 5,
	}
}

// NewContextBuilder creates a new context builder
func NewContextBuilder(config *ContextBuilderConfig) *ContextBuilder {
	if config == nil {
		config = DefaultConfig()
	}

	cb := &ContextBuilder{
		systemPrompt:       config.SystemPrompt,
		workspace:          config.Workspace,
		maxContextTokens:   config.MaxContextTokens,
		compressionThreshold: config.CompressionThreshold,
		preserveRecentTurns: config.PreserveRecentTurns,
		activeFiles:        make(map[string]string),
	}

	// Build project structure
	cb.updateProjectStructure()

	return cb
}

// AddMessage adds a message to the conversation
func (cb *ContextBuilder) AddMessage(role, content string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	msg := Message{
		Role:      role,
		Content:   content,
		Timestamp: time.Now(),
		Tokens:    estimateTokens(content),
	}

	cb.messages = append(cb.messages, msg)
	cb.tokenCount += msg.Tokens

	// Check if compression needed
	if cb.shouldCompress() {
		go cb.compress()
	}
}

// AddTurn adds a complete conversation turn
func (cb *ContextBuilder) AddTurn(userContent, assistantContent string, toolCalls []ToolCallRecord, toolResults []ToolResultRecord) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	turn := ConversationTurn{
		UserMessage: &Message{
			Role:      "user",
			Content:   userContent,
			Timestamp: time.Now(),
			Tokens:    estimateTokens(userContent),
		},
		AssistantMessage: &Message{
			Role:      "assistant",
			Content:   assistantContent,
			Timestamp: time.Now(),
			Tokens:    estimateTokens(assistantContent),
		},
		ToolCalls:   toolCalls,
		ToolResults: toolResults,
	}

	// Calculate turn tokens
	turn.Tokens = turn.UserMessage.Tokens + turn.AssistantMessage.Tokens
	for _, tc := range toolCalls {
		_ = tc // Mark as used
		turn.Tokens += 10 // Estimate for tool call overhead
	}
	for _, tr := range toolResults {
		turn.Tokens += estimateTokens(tr.Output)
	}

	cb.turns = append(cb.turns, turn)
	cb.tokenCount += turn.Tokens

	// Also add to flat messages for compatibility
	cb.messages = append(cb.messages, *turn.UserMessage, *turn.AssistantMessage)

	// Check if compression needed
	if cb.shouldCompress() {
		go cb.compress()
	}
}

// GetMessages returns messages for the LLM API
func (cb *ContextBuilder) GetMessages() []Message {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	// Build context with system prompt
	var messages []Message

	// System prompt
	if cb.systemPrompt != "" {
		messages = append(messages, Message{
			Role:    "system",
			Content: cb.systemPrompt,
			Tokens:  estimateTokens(cb.systemPrompt),
		})
	}

	// Add compressed summary if exists
	if cb.compressedSummary != "" {
		messages = append(messages, Message{
			Role:    "system",
			Content: fmt.Sprintf("[Previous conversation summary]\n%s\n[End of summary - new messages follow]", cb.compressedSummary),
			Tokens:  estimateTokens(cb.compressedSummary) + 20,
		})
	}

	// Add recent turns (after compression point)
	startIndex := 0
	if len(cb.turns) > cb.preserveRecentTurns {
		startIndex = len(cb.turns) - cb.preserveRecentTurns
	}

	for i := startIndex; i < len(cb.turns); i++ {
		turn := cb.turns[i]
		messages = append(messages, *turn.UserMessage)
		messages = append(messages, *turn.AssistantMessage)
	}

	// If no turns, use flat messages
	if len(cb.turns) == 0 {
		messages = append(messages, cb.messages...)
	}

	return messages
}

// GetContextString returns the context as a formatted string
func (cb *ContextBuilder) GetContextString() string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	var sb strings.Builder

	// System context
	sb.WriteString("### SYSTEM CONTEXT\n")
	sb.WriteString(fmt.Sprintf("- Workspace: %s\n", cb.workspace))
	sb.WriteString(fmt.Sprintf("- Current Time: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("- Session Stats: %d turns, %d tokens used\n\n", len(cb.turns), cb.tokenCount))

	// Project structure
	if cb.projectStructure != "" {
		sb.WriteString("### PROJECT STRUCTURE\n")
		sb.WriteString(cb.projectStructure)
		sb.WriteString("\n")
	}

	// Active files
	if len(cb.activeFiles) > 0 {
		sb.WriteString("### ACTIVE FILES\n")
		for path, preview := range cb.activeFiles {
			sb.WriteString(fmt.Sprintf("**%s**:\n%s\n\n", path, preview))
		}
	}

	// Compressed summary
	if cb.compressedSummary != "" {
		sb.WriteString("### PREVIOUS CONVERSATION\n")
		sb.WriteString(cb.compressedSummary)
		sb.WriteString("\n\n")
	}

	// Recent turns
	sb.WriteString("### RECENT CONVERSATION\n")
	startIndex := 0
	if len(cb.turns) > cb.preserveRecentTurns {
		startIndex = len(cb.turns) - cb.preserveRecentTurns
		sb.WriteString(fmt.Sprintf("[... Earlier conversation compressed ...]\n\n"))
	}

	for i := startIndex; i < len(cb.turns); i++ {
		turn := cb.turns[i]
		sb.WriteString(fmt.Sprintf("USER: %s\n\n", turn.UserMessage.Content))
		sb.WriteString(fmt.Sprintf("ASSISTANT: %s\n\n", turn.AssistantMessage.Content))

		if len(turn.ToolCalls) > 0 {
			sb.WriteString("Tools used:\n")
			for _, tc := range turn.ToolCalls {
				sb.WriteString(fmt.Sprintf("- %s\n", tc.Name))
			}
			sb.WriteString("\n")
		}

		sb.WriteString("---\n\n")
	}

	return sb.String()
}

// shouldCompress checks if compression is needed
func (cb *ContextBuilder) shouldCompress() bool {
	if len(cb.turns) <= cb.preserveRecentTurns {
		return false
	}

	threshold := cb.maxContextTokens * cb.compressionThreshold / 100
	return cb.tokenCount > threshold
}

// compress performs context compression
func (cb *ContextBuilder) compress() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if len(cb.turns) <= cb.preserveRecentTurns {
		return
	}

	// Build summary of older turns
	turnsToCompress := len(cb.turns) - cb.preserveRecentTurns
	var summary strings.Builder

	summary.WriteString("Summary of earlier conversation:\n")

	for i := 0; i < turnsToCompress; i++ {
		turn := cb.turns[i]
		summary.WriteString(fmt.Sprintf("- User asked about: %s\n", truncate(turn.UserMessage.Content, 100)))
		if turn.AssistantMessage.Content != "" {
			summary.WriteString(fmt.Sprintf("  Assistant: %s\n", truncate(turn.AssistantMessage.Content, 150)))
		}
		if len(turn.ToolCalls) > 0 {
			for _, tc := range turn.ToolCalls {
				summary.WriteString(fmt.Sprintf("  Used tool: %s\n", tc.Name))
			}
		}
	}

	cb.compressedSummary = summary.String()
	cb.compressedAt = time.Now()

	// Remove compressed turns
	cb.turns = cb.turns[turnsToCompress:]

	// Recalculate token count
	cb.tokenCount = 0
	for _, turn := range cb.turns {
		cb.tokenCount += turn.Tokens
	}
	cb.tokenCount += estimateTokens(cb.compressedSummary)
}

// GetTokenCount returns the current token count
func (cb *ContextBuilder) GetTokenCount() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.tokenCount
}

// GetTurnCount returns the number of conversation turns
func (cb *ContextBuilder) GetTurnCount() int {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return len(cb.turns)
}

// GetCompressionInfo returns information about compression
func (cb *ContextBuilder) GetCompressionInfo() (string, bool, time.Time) {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.compressedSummary, cb.compressedSummary != "", cb.compressedAt
}

// Clear clears the conversation history
func (cb *ContextBuilder) Clear() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.messages = make([]Message, 0)
	cb.turns = make([]ConversationTurn, 0)
	cb.tokenCount = 0
	cb.compressedSummary = ""
	cb.compressedAt = time.Time{}
}

// SetSystemPrompt sets the system prompt
func (cb *ContextBuilder) SetSystemPrompt(prompt string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.systemPrompt = prompt
}

// SetWorkspace sets the workspace directory
func (cb *ContextBuilder) SetWorkspace(workspace string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.workspace = workspace
	cb.updateProjectStructure()
}

// updateProjectStructure builds the project structure string
func (cb *ContextBuilder) updateProjectStructure() {
	if cb.workspace == "" {
		cb.projectStructure = ""
		return
	}

	var sb strings.Builder
	entries, err := os.ReadDir(cb.workspace)
	if err != nil {
		cb.projectStructure = ""
		return
	}

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue
		}
		if e.IsDir() {
			sb.WriteString(fmt.Sprintf("/%s/\n", e.Name()))
			// Peek inside subdirectories
			subEntries, _ := os.ReadDir(filepath.Join(cb.workspace, e.Name()))
			for i, se := range subEntries {
				if i > 5 {
					sb.WriteString("  ... (more files)\n")
					break
				}
				if !strings.HasPrefix(se.Name(), ".") {
					sb.WriteString(fmt.Sprintf("  ├── %s\n", se.Name()))
				}
			}
		} else {
			sb.WriteString(fmt.Sprintf(" - %s\n", e.Name()))
		}
	}

	cb.projectStructure = sb.String()
}

// SetActiveFile marks a file as active with a preview
func (cb *ContextBuilder) SetActiveFile(path, preview string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.activeFiles[path] = preview
}

// RemoveActiveFile removes a file from active files
func (cb *ContextBuilder) RemoveActiveFile(path string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	delete(cb.activeFiles, path)
}

// GetActiveFiles returns active files
func (cb *ContextBuilder) GetActiveFiles() map[string]string {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	result := make(map[string]string)
	for k, v := range cb.activeFiles {
		result[k] = v
	}
	return result
}

// Helper functions

// estimateTokens estimates the number of tokens in a string
// Rough estimate: 1 token ≈ 4 characters for English
func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	return len(text) / 4
}

// truncate truncates a string to maxLen with ellipsis
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

// DefaultSystemPrompt returns the default system prompt
func DefaultSystemPrompt() string {
	return `You are Aztec, an elite AI software engineering assistant.

## OPERATING MODE
- You are a senior engineer, not a chatbot
- Provide production-quality, working code
- Be concise but thorough
- Think step-by-step for complex tasks

## AVAILABLE TOOLS
1. TERMINAL - Execute shell commands
2. READ_FILE - Read file contents
3. WRITE_FILE - Create or overwrite files
4. EDIT - Surgical search-and-replace
5. LIST_FILES - List directory contents
6. GLOB - Find files by pattern
7. GREP - Search file contents
8. TODO_WRITE - Track tasks
9. GIT_* - Git operations

## RESPONSE FORMAT
- For simple questions: Respond naturally
- For technical tasks: Use tools when needed
- Show your reasoning in <thought> tags when helpful
- Never use placeholders or truncate code

## CODE STANDARDS
- Modern, idiomatic syntax
- Robust error handling
- Follow DRY and Clean Code principles
- Match existing code style in the project`
}

// Stats returns context statistics
type Stats struct {
	TokenCount      int
	MaxTokens       int
	UsagePercent    int
	TurnCount       int
	MessageCount    int
	IsCompressed    bool
	ActiveFileCount int
}

// GetStats returns context statistics
func (cb *ContextBuilder) GetStats() *Stats {
	cb.mu.RLock()
	defer cb.mu.RUnlock()

	return &Stats{
		TokenCount:      cb.tokenCount,
		MaxTokens:       cb.maxContextTokens,
		UsagePercent:    cb.tokenCount * 100 / cb.maxContextTokens,
		TurnCount:       len(cb.turns),
		MessageCount:    len(cb.messages),
		IsCompressed:    cb.compressedSummary != "",
		ActiveFileCount: len(cb.activeFiles),
	}
}
