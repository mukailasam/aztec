// Package core provides the core session orchestration and context management.
// Inspired by codex's session and context management patterns.
package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ContextManager builds and manages conversation context
type ContextManager struct {
	workspace          string
	maxContextTokens   int
	currentTokens      int
	compressionThreshold int
	history            []ConversationTurn
}

// ConversationTurn represents a single turn in the conversation
type ConversationTurn struct {
	Timestamp     time.Time
	UserMessage   string
	AgentResponse string
	ToolName      string
	ToolResult    string
	Tokens        int
	IsPlainText   bool
}

// NewContextManager creates a new context manager
func NewContextManager(workspace string, maxTokens int) *ContextManager {
	return &ContextManager{
		workspace:          workspace,
		maxContextTokens:   maxTokens,
		compressionThreshold: int(float64(maxTokens) * 0.8), // 80% of max
		history:            make([]ConversationTurn, 0),
	}
}

// AddTurn adds a conversation turn to history
func (cm *ContextManager) AddTurn(turn ConversationTurn) {
	cm.history = append(cm.history, turn)
	cm.currentTokens += turn.Tokens
}

// BuildContext builds the full context for the LLM
func (cm *ContextManager) BuildContext(currentMessage string) (string, error) {
	var sb strings.Builder

	// 1. SYSTEM CONTEXT
	sb.WriteString("### SYSTEM CONTEXT\n")
	sb.WriteString(fmt.Sprintf("- Workspace: %s\n", cm.workspace))
	sb.WriteString(fmt.Sprintf("- Current Time: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("- Session Stats: %d turns\n\n", len(cm.history)))

	// 2. PROJECT STRUCTURE (2-level deep)
	sb.WriteString("### PROJECT STRUCTURE\n")
	if err := cm.appendProjectStructure(&sb); err != nil {
		return "", fmt.Errorf("failed to build project structure: %w", err)
	}

	// 3. CONVERSATION HISTORY (with truncation if needed)
	sb.WriteString("### CONVERSATION HISTORY\n")
	if err := cm.appendConversationHistory(&sb); err != nil {
		return "", fmt.Errorf("failed to append conversation history: %w", err)
	}

	// 4. CURRENT INSTRUCTION
	sb.WriteString("\n### CURRENT INSTRUCTION\n")
	sb.WriteString(fmt.Sprintf("USER: %s\n", currentMessage))

	return sb.String(), nil
}

// appendProjectStructure adds the project structure to the context
func (cm *ContextManager) appendProjectStructure(sb *strings.Builder) error {
	entries, err := os.ReadDir(cm.workspace)
	if err != nil {
		return err
	}

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue // Skip hidden files and common large directories
		}
		if e.IsDir() {
			sb.WriteString(fmt.Sprintf("/%s/\n", e.Name()))
			// Peek inside subdirectories (1 level deep, max 5 items)
			subEntries, err := os.ReadDir(filepath.Join(cm.workspace, e.Name()))
			if err != nil {
				continue
			}
			count := 0
			for _, se := range subEntries {
				if count >= 5 {
					sb.WriteString("  ... (more files)\n")
					break
				}
				if !strings.HasPrefix(se.Name(), ".") {
					sb.WriteString(fmt.Sprintf("  ├── %s\n", se.Name()))
					count++
				}
			}
		} else {
			sb.WriteString(fmt.Sprintf(" - %s\n", e.Name()))
		}
	}
	sb.WriteString("\n")
	return nil
}

// appendConversationHistory adds conversation history to the context
func (cm *ContextManager) appendConversationHistory(sb *strings.Builder) error {
	if len(cm.history) == 0 {
		sb.WriteString("[No previous conversation]\n")
		return nil
	}

	// Check if we need to compress
	if cm.currentTokens > cm.compressionThreshold {
		sb.WriteString("[Earlier conversation compressed]\n")
		// Show only recent turns
		startIdx := len(cm.history) - 5
		if startIdx < 0 {
			startIdx = 0
		}
		for i := startIdx; i < len(cm.history); i++ {
			cm.appendTurn(sb, cm.history[i])
		}
	} else {
		// Show all turns (max 10 to avoid overwhelming)
		startIdx := 0
		if len(cm.history) > 10 {
			startIdx = len(cm.history) - 10
			sb.WriteString("[... Earlier history truncated ...]\n")
		}
		for i := startIdx; i < len(cm.history); i++ {
			cm.appendTurn(sb, cm.history[i])
		}
	}

	return nil
}

// appendTurn appends a single turn to the context
func (cm *ContextManager) appendTurn(sb *strings.Builder, turn ConversationTurn) {
	sb.WriteString(fmt.Sprintf("USER: %s\n", turn.UserMessage))

	if turn.IsPlainText {
		sb.WriteString("ASSISTANT: (chat response)\n")
	} else if turn.AgentResponse != "" {
		sb.WriteString(fmt.Sprintf("ASSISTANT THOUGHT: %s\n", turn.AgentResponse))
		if turn.ToolName != "" {
			sb.WriteString(fmt.Sprintf("ASSISTANT ACTION: %s\n", turn.ToolName))
		}
	}

	if turn.ToolResult != "" {
		// Truncate long results
		result := turn.ToolResult
		if len(result) > 500 {
			result = result[:500] + "\n[... Content Truncated ...]"
		}
		sb.WriteString(fmt.Sprintf("SYSTEM RESULT: %s\n", result))
	}

	sb.WriteString("---\n")
}

// Compress compresses the conversation history
func (cm *ContextManager) Compress() (summary string, tokensSaved int, err error) {
	if len(cm.history) < 3 {
		return "", 0, nil // Nothing to compress
	}

	// Keep only the last 3 turns
	keptTurns := cm.history[len(cm.history)-3:]
	removedTurns := cm.history[:len(cm.history)-3]

	// Calculate tokens saved
	for _, turn := range removedTurns {
		tokensSaved += turn.Tokens
	}

	// Build summary of removed turns
	summary = cm.buildCompressionSummary(removedTurns)

	// Keep only recent turns
	cm.history = keptTurns
	cm.currentTokens -= tokensSaved

	return summary, tokensSaved, nil
}

// buildCompressionSummary creates a summary of compressed turns
func (cm *ContextManager) buildCompressionSummary(turns []ConversationTurn) string {
	if len(turns) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Previous work completed (%d turns):\n", len(turns)))

	toolUsage := make(map[string]int)
	for _, turn := range turns {
		if turn.ToolName != "" {
			toolUsage[turn.ToolName]++
		}
	}

	for tool, count := range toolUsage {
		sb.WriteString(fmt.Sprintf("- %s: %d times\n", tool, count))
	}

	return sb.String()
}

// GetTurnCount returns the number of turns in history
func (cm *ContextManager) GetTurnCount() int {
	return len(cm.history)
}

// GetCurrentTokens returns the current token count
func (cm *ContextManager) GetCurrentTokens() int {
	return cm.currentTokens
}

// Clear clears the conversation history
func (cm *ContextManager) Clear() {
	cm.history = nil
	cm.currentTokens = 0
}

// GetRecentTurns returns the most recent turns
func (cm *ContextManager) GetRecentTurns(count int) []ConversationTurn {
	if count >= len(cm.history) {
		return cm.history
	}
	return cm.history[len(cm.history)-count:]
}

// NeedsCompression checks if the conversation needs compression
func (cm *ContextManager) NeedsCompression() bool {
	return cm.currentTokens > cm.compressionThreshold
}
