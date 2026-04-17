// Package core provides multi-agent control and orchestration.
// Inspired by codex's hierarchical agent system with spawn/message capabilities.
package core

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

// AgentStatus represents the status of an agent
type AgentStatus string

const (
	AgentStatusIdle       AgentStatus = "idle"
	AgentStatusWorking    AgentStatus = "working"
	AgentStatusWaiting    AgentStatus = "waiting"
	AgentStatusCompleted  AgentStatus = "completed"
	AgentStatusFailed     AgentStatus = "failed"
)

// AgentInfo contains information about an agent
type AgentInfo struct {
	ID           string      `json:"id"`
	Nickname     string      `json:"nickname"`
	Role         string      `json:"role"`
	ParentID     string      `json:"parent_id,omitempty"`
	Depth        int         `json:"depth"`
	Status       AgentStatus `json:"status"`
	CreatedAt    time.Time   `json:"created_at"`
	LastActiveAt time.Time   `json:"last_active_at"`
	Instructions string      `json:"instructions,omitempty"`
	CurrentTask  string      `json:"current_task,omitempty"`
}

// AgentMessage represents a message between agents
type AgentMessage struct {
	ID        string    `json:"id"`
	FromID    string    `json:"from_id"`
	ToID      string    `json:"to_id"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
	Interrupt bool      `json:"interrupt,omitempty"`
}

// AgentControl manages multi-agent orchestration
type AgentControl struct {
	mu            sync.RWMutex
	agents        map[string]*AgentInfo
	messages      map[string][]*AgentMessage
	maxDepth      int
	maxConcurrent int
	rootAgentID   string
}

// AgentConfig configures agent spawning
type AgentConfig struct {
	Role         string `json:"role"`
	Nickname     string `json:"nickname"`
	Instructions string `json:"instructions"`
	ParentID     string `json:"parent_id,omitempty"`
}

// NewAgentControl creates a new agent control system
func NewAgentControl(maxDepth, maxConcurrent int) *AgentControl {
	return &AgentControl{
		agents:        make(map[string]*AgentInfo),
		messages:      make(map[string][]*AgentMessage),
		maxDepth:      maxDepth,
		maxConcurrent: maxConcurrent,
	}
}

// SpawnAgent creates a new agent
func (ac *AgentControl) SpawnAgent(config AgentConfig) (*AgentInfo, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	// Check depth limit
	var parentDepth int
	if config.ParentID != "" {
		parent, ok := ac.agents[config.ParentID]
		if !ok {
			return nil, fmt.Errorf("parent agent not found: %s", config.ParentID)
		}
		parentDepth = parent.Depth
	}

	newDepth := parentDepth + 1
	if newDepth > ac.maxDepth {
		return nil, fmt.Errorf("maximum agent depth (%d) exceeded", ac.maxDepth)
	}

	// Check concurrent agent limit
	activeCount := ac.countActiveAgents()
	if activeCount >= ac.maxConcurrent {
		return nil, fmt.Errorf("maximum concurrent agents (%d) reached", ac.maxConcurrent)
	}

	// Create the agent
	agentID := uuid.New().String()
	agent := &AgentInfo{
		ID:           agentID,
		Nickname:     config.Nickname,
		Role:         config.Role,
		ParentID:     config.ParentID,
		Depth:        newDepth,
		Status:       AgentStatusIdle,
		CreatedAt:    time.Now(),
		LastActiveAt: time.Now(),
		Instructions: config.Instructions,
	}

	ac.agents[agentID] = agent

	// Initialize message queue
	ac.messages[agentID] = make([]*AgentMessage, 0)

	return agent, nil
}

// SpawnRootAgent creates the root agent for a session
func (ac *AgentControl) SpawnRootAgent(role, nickname, instructions string) (*AgentInfo, error) {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	if ac.rootAgentID != "" {
		return nil, fmt.Errorf("root agent already exists: %s", ac.rootAgentID)
	}

	agentID := uuid.New().String()
	agent := &AgentInfo{
		ID:           agentID,
		Nickname:     nickname,
		Role:         role,
		ParentID:     "",
		Depth:        0,
		Status:       AgentStatusIdle,
		CreatedAt:    time.Now(),
		LastActiveAt: time.Now(),
		Instructions: instructions,
	}

	ac.agents[agentID] = agent
	ac.messages[agentID] = make([]*AgentMessage, 0)
	ac.rootAgentID = agentID

	return agent, nil
}

// SendMessage sends a message to an agent
func (ac *AgentControl) SendMessage(toID, content string, interrupt bool) error {
	return ac.SendMessageFrom("", toID, content, interrupt)
}

// SendMessageFrom sends a message from one agent to another
func (ac *AgentControl) SendMessageFrom(fromID, toID, content string, interrupt bool) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	// Verify recipient exists
	recipient, ok := ac.agents[toID]
	if !ok {
		return fmt.Errorf("agent not found: %s", toID)
	}

	// Verify sender exists (if provided)
	if fromID != "" {
		if _, ok := ac.agents[fromID]; !ok {
			return fmt.Errorf("sender agent not found: %s", fromID)
		}
	}

	// Create the message
	msg := &AgentMessage{
		ID:        uuid.New().String(),
		FromID:    fromID,
		ToID:      toID,
		Content:   content,
		Timestamp: time.Now(),
		Interrupt: interrupt,
	}

	// Add to recipient's message queue
	ac.messages[toID] = append(ac.messages[toID], msg)

	// Update recipient status if interrupt
	if interrupt {
		recipient.Status = AgentStatusWaiting
		recipient.LastActiveAt = time.Now()
	}

	return nil
}

// GetMessages retrieves pending messages for an agent
func (ac *AgentControl) GetMessages(agentID string) ([]*AgentMessage, error) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	messages, ok := ac.messages[agentID]
	if !ok {
		return nil, fmt.Errorf("agent not found: %s", agentID)
	}

	// Return copy to avoid race conditions
	result := make([]*AgentMessage, len(messages))
	copy(result, messages)

	return result, nil
}

// ClearMessages clears messages for an agent
func (ac *AgentControl) ClearMessages(agentID string) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	if _, ok := ac.messages[agentID]; !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	ac.messages[agentID] = make([]*AgentMessage, 0)
	return nil
}

// UpdateAgentStatus updates an agent's status
func (ac *AgentControl) UpdateAgentStatus(agentID string, status AgentStatus) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	agent, ok := ac.agents[agentID]
	if !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	agent.Status = status
	agent.LastActiveAt = time.Now()
	return nil
}

// UpdateAgentTask updates an agent's current task
func (ac *AgentControl) UpdateAgentTask(agentID, task string) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	agent, ok := ac.agents[agentID]
	if !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	agent.CurrentTask = task
	agent.LastActiveAt = time.Now()
	return nil
}

// GetAgent retrieves an agent's info
func (ac *AgentControl) GetAgent(agentID string) (*AgentInfo, error) {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	agent, ok := ac.agents[agentID]
	if !ok {
		return nil, fmt.Errorf("agent not found: %s", agentID)
	}

	// Return copy
	agentCopy := *agent
	return &agentCopy, nil
}

// GetAllAgents returns all agents
func (ac *AgentControl) GetAllAgents() []*AgentInfo {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	result := make([]*AgentInfo, 0, len(ac.agents))
	for _, agent := range ac.agents {
		agentCopy := *agent
		result = append(result, &agentCopy)
	}

	return result
}

// GetActiveAgents returns all active agents
func (ac *AgentControl) GetActiveAgents() []*AgentInfo {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	result := make([]*AgentInfo, 0)
	for _, agent := range ac.agents {
		if agent.Status == AgentStatusIdle || agent.Status == AgentStatusWorking {
			agentCopy := *agent
			result = append(result, &agentCopy)
		}
	}

	return result
}

// GetAgentHierarchy returns the agent hierarchy tree
func (ac *AgentControl) GetAgentHierarchy() *AgentNode {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	if ac.rootAgentID == "" {
		return nil
	}

	return ac.buildHierarchy(ac.rootAgentID)
}

// AgentNode represents a node in the agent hierarchy
type AgentNode struct {
	Agent    *AgentInfo
	Children []*AgentNode
}

// buildHierarchy recursively builds the agent hierarchy
func (ac *AgentControl) buildHierarchy(agentID string) *AgentNode {
	agent := ac.agents[agentID]
	if agent == nil {
		return nil
	}

	node := &AgentNode{
		Agent:    agent,
		Children: make([]*AgentNode, 0),
	}

	// Find children
	for _, other := range ac.agents {
		if other.ParentID == agentID {
			childNode := ac.buildHierarchy(other.ID)
			if childNode != nil {
				node.Children = append(node.Children, childNode)
			}
		}
	}

	return node
}

// CompleteAgent marks an agent as completed
func (ac *AgentControl) CompleteAgent(agentID string) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	agent, ok := ac.agents[agentID]
	if !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	agent.Status = AgentStatusCompleted
	agent.LastActiveAt = time.Now()
	return nil
}

// FailAgent marks an agent as failed
func (ac *AgentControl) FailAgent(agentID, reason string) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	agent, ok := ac.agents[agentID]
	if !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	agent.Status = AgentStatusFailed
	agent.CurrentTask = fmt.Sprintf("Failed: %s", reason)
	agent.LastActiveAt = time.Now()
	return nil
}

// RemoveAgent removes an agent from the system
func (ac *AgentControl) RemoveAgent(agentID string) error {
	ac.mu.Lock()
	defer ac.mu.Unlock()

	if _, ok := ac.agents[agentID]; !ok {
		return fmt.Errorf("agent not found: %s", agentID)
	}

	delete(ac.agents, agentID)
	delete(ac.messages, agentID)
	return nil
}

// countActiveAgents counts currently active agents
func (ac *AgentControl) countActiveAgents() int {
	count := 0
	for _, agent := range ac.agents {
		if agent.Status == AgentStatusIdle || agent.Status == AgentStatusWorking {
			count++
		}
	}
	return count
}

// GetAgentCount returns the total number of agents
func (ac *AgentControl) GetAgentCount() int {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	return len(ac.agents)
}

// GetRootAgentID returns the root agent ID
func (ac *AgentControl) GetRootAgentID() string {
	ac.mu.RLock()
	defer ac.mu.RUnlock()
	return ac.rootAgentID
}

// HasPendingMessages checks if an agent has pending messages
func (ac *AgentControl) HasPendingMessages(agentID string) bool {
	ac.mu.RLock()
	defer ac.mu.RUnlock()

	messages, ok := ac.messages[agentID]
	if !ok {
		return false
	}

	return len(messages) > 0
}

// WaitForAgent waits for an agent to reach a specific status
func (ac *AgentControl) WaitForAgent(ctx context.Context, agentID string, targetStatus AgentStatus) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			agent, err := ac.GetAgent(agentID)
			if err != nil {
				return err
			}
			if agent.Status == targetStatus {
				return nil
			}
		}
	}
}
