// Package session provides session persistence, checkpoint, and fork capabilities.
package session

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/engine"
)

// Checkpoint represents a session checkpoint for resume/fork
type Checkpoint struct {
	ID            string                `json:"id"`
	ParentID      string                `json:"parent_id,omitempty"`
	CreatedAt     time.Time             `json:"created_at"`
	Workspace     string                `json:"workspace"`
	Model         string                `json:"model"`
	Provider      string                `json:"provider"`
	SystemPrompt  string                `json:"system_prompt"`
	ApprovalMode  config.ApprovalMode   `json:"approval_mode"`
	Conversation  []engine.ConversationTurn `json:"conversation"`
	Metrics       *engine.SessionMetrics    `json:"metrics"`
	Tags          []string            `json:"tags,omitempty"`
	UserNotes     string              `json:"user_notes,omitempty"`
	Metadata      map[string]any      `json:"metadata,omitempty"`
}

// Manager manages session persistence and retrieval
type Manager struct {
	mu         sync.RWMutex
	sessionsDir string
	checkpoints map[string]*Checkpoint
}

// NewManager creates a new session manager
func NewManager(configDir string) (*Manager, error) {
	sessionsDir := filepath.Join(configDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		return nil, err
	}
	
	manager := &Manager{
		sessionsDir: sessionsDir,
		checkpoints: make(map[string]*Checkpoint),
	}
	
	if err := manager.loadAll(); err != nil {
		return nil, err
	}
	
	return manager, nil
}

// loadAll loads all checkpoints from disk
func (m *Manager) loadAll() error {
	entries, err := os.ReadDir(m.sessionsDir)
	if err != nil {
		return err
	}
	
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		
		filePath := filepath.Join(m.sessionsDir, entry.Name())
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}
		
		var checkpoint Checkpoint
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			continue
		}
		
		m.checkpoints[checkpoint.ID] = &checkpoint
	}
	
	return nil
}

// SaveCheckpoint saves a session checkpoint
func (m *Manager) SaveCheckpoint(ctx context.Context, checkpoint *Checkpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	if checkpoint.ID == "" {
		checkpoint.ID = uuid.New().String()
	}
	if checkpoint.CreatedAt.IsZero() {
		checkpoint.CreatedAt = time.Now()
	}
	
	// Save to file
	filePath := filepath.Join(m.sessionsDir, fmt.Sprintf("%s.json", checkpoint.ID))
	data, err := json.MarshalIndent(checkpoint, "", "  ")
	if err != nil {
		return err
	}
	
	// Atomic write: write to temp file, then rename
	tempPath := filePath + ".tmp"
	if err := os.WriteFile(tempPath, data, 0644); err != nil {
		return err
	}
	
	if err := os.Rename(tempPath, filePath); err != nil {
		return err
	}
	
	m.checkpoints[checkpoint.ID] = checkpoint
	return nil
}

// GetCheckpoint retrieves a checkpoint by ID
func (m *Manager) GetCheckpoint(ctx context.Context, id string) (*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	checkpoint, exists := m.checkpoints[id]
	if !exists {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	
	// Return deep copy
	data, err := json.Marshal(checkpoint)
	if err != nil {
		return nil, err
	}
	
	var copy Checkpoint
	if err := json.Unmarshal(data, &copy); err != nil {
		return nil, err
	}
	
	return &copy, nil
}

// ListCheckpoints lists all checkpoints with optional filtering
func (m *Manager) ListCheckpoints(ctx context.Context, workspace string, limit int) ([]*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	var results []*Checkpoint
	for _, checkpoint := range m.checkpoints {
		if workspace != "" && checkpoint.Workspace != workspace {
			continue
		}
		results = append(results, checkpoint)
	}
	
	// Sort by created_at descending
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})
	
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	
	return results, nil
}

// DeleteCheckpoint deletes a checkpoint
func (m *Manager) DeleteCheckpoint(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	if _, exists := m.checkpoints[id]; !exists {
		return fmt.Errorf("session not found: %s", id)
	}
	
	filePath := filepath.Join(m.sessionsDir, fmt.Sprintf("%s.json", id))
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	
	delete(m.checkpoints, id)
	return nil
}

// ForkCheckpoint creates a new checkpoint branching from an existing one
func (m *Manager) ForkCheckpoint(ctx context.Context, parentID string, newTags []string) (*Checkpoint, error) {
	m.mu.RLock()
	parent, exists := m.checkpoints[parentID]
	m.mu.RUnlock()
	
	if !exists {
		return nil, fmt.Errorf("parent session not found: %s", parentID)
	}
	
	// Create fork
	fork := &Checkpoint{
		ID:           uuid.New().String(),
		ParentID:     parent.ID,
		CreatedAt:    time.Now(),
		Workspace:    parent.Workspace,
		Model:        parent.Model,
		Provider:     parent.Provider,
		SystemPrompt: parent.SystemPrompt,
		ApprovalMode: parent.ApprovalMode,
		// Copy conversation up to this point
		Conversation: make([]engine.ConversationTurn, len(parent.Conversation)),
		Metrics: &engine.SessionMetrics{
			SessionID: uuid.New().String(), // New session ID
			StartTime: time.Now(),
		},
		Tags:      append(append([]string{}, parent.Tags...), newTags...),
		UserNotes: fmt.Sprintf("Forked from %s on %s", parent.ID[:8], time.Now().Format("2006-01-02 15:04")),
		Metadata:  parent.Metadata,
	}
	
	copy(fork.Conversation, parent.Conversation)
	
	if err := m.SaveCheckpoint(ctx, fork); err != nil {
		return nil, err
	}
	
	return fork, nil
}

// SearchCheckpoints searches checkpoints by query
func (m *Manager) SearchCheckpoints(ctx context.Context, query string) ([]*Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	query = strings.ToLower(query)
	var results []*Checkpoint
	
	for _, checkpoint := range m.checkpoints {
		// Search in tags, notes, workspace
		if strings.Contains(strings.ToLower(checkpoint.Workspace), query) ||
		   strings.Contains(strings.ToLower(checkpoint.UserNotes), query) {
			results = append(results, checkpoint)
			continue
		}
		
		for _, tag := range checkpoint.Tags {
			if strings.Contains(strings.ToLower(tag), query) {
				results = append(results, checkpoint)
				break
			}
		}
	}
	
	return results, nil
}

// GetCheckpointTree returns the checkpoint hierarchy
func (m *Manager) GetCheckpointTree(ctx context.Context, rootID string) (*CheckpointNode, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	root, exists := m.checkpoints[rootID]
	if !exists {
		return nil, fmt.Errorf("checkpoint not found: %s", rootID)
	}
	
	return m.buildTree(root), nil
}

// CheckpointNode represents a node in the checkpoint tree
type CheckpointNode struct {
	Checkpoint *Checkpoint
	Children   []*CheckpointNode
}

// buildTree recursively builds the checkpoint tree
func (m *Manager) buildTree(parent *Checkpoint) *CheckpointNode {
	node := &CheckpointNode{
		Checkpoint: parent,
		Children:   make([]*CheckpointNode, 0),
	}
	
	// Find children
	for _, checkpoint := range m.checkpoints {
		if checkpoint.ParentID == parent.ID {
			childNode := m.buildTree(checkpoint)
			if childNode != nil {
				node.Children = append(node.Children, childNode)
			}
		}
	}
	
	return node
}

// ExportToMarkdown exports a checkpoint to Markdown format
func (m *Manager) ExportToMarkdown(ctx context.Context, id string, outputPath string) error {
	checkpoint, err := m.GetCheckpoint(ctx, id)
	if err != nil {
		return err
	}
	
	var sb strings.Builder
	
	sb.WriteString(fmt.Sprintf("# Aztec Session: %s\n\n", id[:8]))
	sb.WriteString(fmt.Sprintf("**Date:** %s\n\n", checkpoint.CreatedAt.Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("**Workspace:** %s\n\n", checkpoint.Workspace))
	sb.WriteString(fmt.Sprintf("**Model:** %s (%s)\n\n", checkpoint.Model, checkpoint.Provider))
	
	if len(checkpoint.Tags) > 0 {
		sb.WriteString(fmt.Sprintf("**Tags:** %s\n\n", strings.Join(checkpoint.Tags, ", ")))
	}
	
	if checkpoint.UserNotes != "" {
		sb.WriteString(fmt.Sprintf("**Notes:** %s\n\n", checkpoint.UserNotes))
	}
	
	// Session summary
	sb.WriteString("## Summary\n\n")
	sb.WriteString(fmt.Sprintf("- **Total Turns:** %d\n", checkpoint.Metrics.TotalTurns))
	sb.WriteString(fmt.Sprintf("- **Tool Calls:** %d\n", checkpoint.Metrics.ToolCalls))
	sb.WriteString(fmt.Sprintf("- **API Calls:** %d\n", checkpoint.Metrics.APICalls))
	sb.WriteString(fmt.Sprintf("- **Duration:** %v\n\n", checkpoint.Metrics.EndTime.Sub(checkpoint.Metrics.StartTime).Round(time.Second)))
	
	// Conversation
	sb.WriteString("## Conversation\n\n")
	for i, turn := range checkpoint.Conversation {
		sb.WriteString(fmt.Sprintf("### Turn %d\n\n", i+1))
		sb.WriteString(fmt.Sprintf("**User:** %s\n\n", turn.UserMessage))
		
		if turn.IsPlainText {
			sb.WriteString("**Assistant:** (chat response)\n\n")
		} else if turn.AgentResponse != nil {
			sb.WriteString(fmt.Sprintf("**Assistant Thought:** %s\n\n", turn.AgentResponse.Thought))
			sb.WriteString(fmt.Sprintf("**Action:** %s\n\n", turn.AgentResponse.Tool))
		}
		
		if turn.ToolResult != nil {
			sb.WriteString(fmt.Sprintf("**Result:**\n```\n%s\n```\n\n", truncateString(turn.ToolResult.Content, 1000)))
		}
		
		sb.WriteString("---\n\n")
	}
	
	return os.WriteFile(outputPath, []byte(sb.String()), 0644)
}

// ExportToJSONL exports a checkpoint to JSONL format
func (m *Manager) ExportToJSONL(ctx context.Context, id string, outputPath string) error {
	checkpoint, err := m.GetCheckpoint(ctx, id)
	if err != nil {
		return err
	}
	
	file, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer file.Close()
	
	writer := bufio.NewWriter(file)
	
	// Session start
	writeJSONL(writer, map[string]any{
		"type":       "session_start",
		"timestamp":  checkpoint.CreatedAt.Format(time.RFC3339),
		"session_id": checkpoint.ID,
		"workspace":  checkpoint.Workspace,
		"model":      checkpoint.Model,
		"provider":   checkpoint.Provider,
	})
	
	// Conversation turns
	for i, turn := range checkpoint.Conversation {
		// User input
		writeJSONL(writer, map[string]any{
			"type":      "user_input",
			"timestamp": turn.Timestamp.Format(time.RFC3339),
			"turn":      i + 1,
			"content":   turn.UserMessage,
		})
		
		// Agent response
		if turn.AgentResponse != nil {
			writeJSONL(writer, map[string]any{
				"type":      "agent_thought",
				"timestamp": turn.Timestamp.Format(time.RFC3339),
				"content":   turn.AgentResponse.Thought,
			})
			
			if turn.AgentResponse.Tool != "" {
				writeJSONL(writer, map[string]any{
					"type":      "tool_call",
					"timestamp": turn.Timestamp.Format(time.RFC3339),
					"tool":      turn.AgentResponse.Tool,
					"params": map[string]any{
						"command": turn.AgentResponse.Command,
						"path":    turn.AgentResponse.Path,
						"content": turn.AgentResponse.Content,
					},
				})
			}
		}
		
		// Tool result
		if turn.ToolResult != nil {
			writeJSONL(writer, map[string]any{
				"type":      "tool_result",
				"timestamp": turn.Timestamp.Format(time.RFC3339),
				"success":   turn.ToolResult.Success,
				"content":   turn.ToolResult.Content,
			})
		}
	}
	
	// Session end
	writeJSONL(writer, map[string]any{
		"type":      "session_end",
		"timestamp": checkpoint.Metrics.EndTime.Format(time.RFC3339),
		"metrics":   checkpoint.Metrics,
	})
	
	return writer.Flush()
}

func writeJSONL(writer *bufio.Writer, v any) {
	data, _ := json.Marshal(v)
	writer.Write(data)
	writer.WriteByte('\n')
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n... [truncated]"
}

// GetSessionCount returns the total number of sessions
func (m *Manager) GetSessionCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.checkpoints)
}

// GetRecentSessions returns the N most recent sessions
func (m *Manager) GetRecentSessions(ctx context.Context, limit int) ([]*Checkpoint, error) {
	return m.ListCheckpoints(ctx, "", limit)
}

// CleanupOldSessions removes sessions older than the specified duration
func (m *Manager) CleanupOldSessions(ctx context.Context, maxAge time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	cutoff := time.Now().Add(-maxAge)
	
	for id, checkpoint := range m.checkpoints {
		if checkpoint.CreatedAt.Before(cutoff) {
			filePath := filepath.Join(m.sessionsDir, fmt.Sprintf("%s.json", id))
			os.Remove(filePath)
			delete(m.checkpoints, id)
		}
	}

	return nil
}

// SessionInfo contains metadata about a saved session
type SessionInfo struct {
	ID            string    `json:"id"`
	Workspace     string    `json:"workspace"`
	Model         string    `json:"model"`
	Provider      string    `json:"provider"`
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
	TurnCount     int       `json:"turn_count"`
	ToolCallCount int       `json:"tool_call_count"`
	TokenCount    int       `json:"token_count"`
	Summary       string    `json:"summary"`
}
