// Package core provides multi-agent integration with the session engine.
package core

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/engine"
	"github.com/user/aztec/internal/provider"
)

// AgentIntegration integrates multi-agent capabilities with session tracking
type AgentIntegration struct {
	mu            sync.RWMutex
	agentControl  *AgentControl
	sessions      map[string]*engine.SessionTracker // agentID -> session
	config        *config.Config
	maxDepth      int
	maxConcurrent int
}

// SpawnAgentConfig configures agent spawning for integration
type SpawnAgentConfig struct {
	Role         string            `json:"role"`
	Nickname     string            `json:"nickname"`
	Instructions string            `json:"instructions"`
	Model        string            `json:"model,omitempty"`        // Override model
	Provider     string            `json:"provider,omitempty"`     // Override provider
	Tools        []string          `json:"tools,omitempty"`        // Restricted tool set
	ParentID     string            `json:"parent_id,omitempty"`
	Metadata     map[string]any    `json:"metadata,omitempty"`
}

// AgentResult represents the result of an agent's work
type AgentResult struct {
	AgentID   string    `json:"agent_id"`
	Status    string    `json:"status"`
	Output    string    `json:"output"`
	Duration  time.Duration `json:"duration"`
	Tokens    int       `json:"tokens"`
	ToolCalls int       `json:"tool_calls"`
}

// NewAgentIntegration creates a new agent integration
func NewAgentIntegration(cfg *config.Config, maxDepth, maxConcurrent int) *AgentIntegration {
	return &AgentIntegration{
		agentControl:  NewAgentControl(maxDepth, maxConcurrent),
		sessions:      make(map[string]*engine.SessionTracker),
		config:        cfg,
		maxDepth:      maxDepth,
		maxConcurrent: maxConcurrent,
	}
}

// SpawnAgent spawns a new sub-agent with the given configuration
func (ai *AgentIntegration) SpawnAgent(ctx context.Context, cfg SpawnAgentConfig, parentAgentID string) (*AgentInfo, error) {
	ai.mu.Lock()
	defer ai.mu.Unlock()

	// Create agent config for AgentControl
	agentCfg := AgentConfig{
		Role:         cfg.Role,
		Nickname:     cfg.Nickname,
		Instructions: cfg.Instructions,
		ParentID:     parentAgentID,
	}

	// Spawn the agent
	agent, err := ai.agentControl.SpawnAgent(agentCfg)
	if err != nil {
		return nil, err
	}

	// Note: Session creation would require a terminal interface
	// For now, we track the agent but session creation is deferred
	// until the agent actually needs to interact

	return agent, nil
}

// SpawnRootAgent creates the root agent for a session
func (ai *AgentIntegration) SpawnRootAgent(role, nickname, instructions string) (*AgentInfo, error) {
	ai.mu.Lock()
	defer ai.mu.Unlock()

	return ai.agentControl.SpawnRootAgent(role, nickname, instructions)
}

// SendMessage sends a message to an agent
func (ai *AgentIntegration) SendMessage(agentID, content string, interrupt bool) error {
	return ai.agentControl.SendMessage(agentID, content, interrupt)
}

// WaitForResult waits for an agent to complete and returns the result
func (ai *AgentIntegration) WaitForResult(ctx context.Context, agentID string, pollInterval time.Duration) (*AgentResult, error) {
	if pollInterval == 0 {
		pollInterval = 100 * time.Millisecond
	}

	startTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			agent, err := ai.agentControl.GetAgent(agentID)
			if err != nil {
				return nil, err
			}

			if agent.Status == AgentStatusCompleted {
				// Get result from message queue
				messages, err := ai.agentControl.GetMessages(agentID)
				if err != nil {
					return nil, err
				}

				var output string
				if len(messages) > 0 {
					output = messages[len(messages)-1].Content
				}

				return &AgentResult{
					AgentID:  agentID,
					Status:   "completed",
					Output:   output,
					Duration: time.Since(startTime),
				}, nil
			}

			if agent.Status == AgentStatusFailed {
				return &AgentResult{
					AgentID:  agentID,
					Status:   "failed",
					Output:   agent.CurrentTask,
					Duration: time.Since(startTime),
				}, nil
			}

			time.Sleep(pollInterval)
		}
	}
}

// GetAgentStatus returns the status of an agent
func (ai *AgentIntegration) GetAgentStatus(agentID string) (*AgentInfo, error) {
	return ai.agentControl.GetAgent(agentID)
}

// GetAgentHierarchy returns the agent hierarchy tree
func (ai *AgentIntegration) GetAgentHierarchy() *AgentNode {
	return ai.agentControl.GetAgentHierarchy()
}

// ListAgents returns all agents
func (ai *AgentIntegration) ListAgents() []*AgentInfo {
	return ai.agentControl.GetAllAgents()
}

// GetActiveAgents returns all active agents
func (ai *AgentIntegration) GetActiveAgents() []*AgentInfo {
	return ai.agentControl.GetActiveAgents()
}

// CompleteAgent marks an agent as completed with output
func (ai *AgentIntegration) CompleteAgent(agentID string, output string) error {
	ai.mu.Lock()
	defer ai.mu.Unlock()

	// Send completion message
	if err := ai.agentControl.SendMessage(agentID, output, false); err != nil {
		return err
	}

	return ai.agentControl.CompleteAgent(agentID)
}

// FailAgent marks an agent as failed
func (ai *AgentIntegration) FailAgent(agentID string, reason string) error {
	return ai.agentControl.FailAgent(agentID, reason)
}

// GetPendingMessages retrieves pending messages for an agent
func (ai *AgentIntegration) GetPendingMessages(agentID string) ([]*AgentMessage, error) {
	return ai.agentControl.GetMessages(agentID)
}

// ClearPendingMessages clears pending messages for an agent
func (ai *AgentIntegration) ClearPendingMessages(agentID string) error {
	return ai.agentControl.ClearMessages(agentID)
}

// GetAgentCount returns the total number of agents
func (ai *AgentIntegration) GetAgentCount() int {
	return ai.agentControl.GetAgentCount()
}

// GetActiveCount returns the number of active agents
func (ai *AgentIntegration) GetActiveCount() int {
	return len(ai.agentControl.GetActiveAgents())
}

// CanSpawnMore checks if more agents can be spawned
func (ai *AgentIntegration) CanSpawnMore() bool {
	return ai.GetActiveCount() < ai.maxConcurrent
}

// GetMaxDepth returns the maximum agent depth
func (ai *AgentIntegration) GetMaxDepth() int {
	return ai.maxDepth
}

// GetMaxConcurrent returns the maximum concurrent agents
func (ai *AgentIntegration) GetMaxConcurrent() int {
	return ai.maxConcurrent
}

// GetAgentTreeJSON returns the agent hierarchy as a JSON-serializable structure
func (ai *AgentIntegration) GetAgentTreeJSON() any {
	hierarchy := ai.GetAgentHierarchy()
	if hierarchy == nil {
		return nil
	}
	return agentNodeToJSON(hierarchy)
}

func agentNodeToJSON(node *AgentNode) any {
	if node == nil {
		return nil
	}

	result := map[string]any{
		"agent": map[string]any{
			"id":            node.Agent.ID,
			"nickname":      node.Agent.Nickname,
			"role":          node.Agent.Role,
			"status":        node.Agent.Status,
			"depth":         node.Agent.Depth,
			"current_task":  node.Agent.CurrentTask,
			"last_active":   node.Agent.LastActiveAt.Format(time.RFC3339),
		},
	}

	if len(node.Children) > 0 {
		children := make([]any, len(node.Children))
		for i, child := range node.Children {
			children[i] = agentNodeToJSON(child)
		}
		result["children"] = children
	}

	return result
}

// SpawnAndWait spawns an agent and waits for completion
func (ai *AgentIntegration) SpawnAndWait(ctx context.Context, cfg SpawnAgentConfig, parentID string) (*AgentResult, error) {
	agent, err := ai.SpawnAgent(ctx, cfg, parentID)
	if err != nil {
		return nil, err
	}

	// Send initial instructions
	if err := ai.SendMessage(agent.ID, cfg.Instructions, false); err != nil {
		return nil, err
	}

	// Wait for completion
	return ai.WaitForResult(ctx, agent.ID, 0)
}

// ParallelSpawn spawns multiple agents in parallel
func (ai *AgentIntegration) ParallelSpawn(ctx context.Context, configs []SpawnAgentConfig, parentID string) ([]string, error) {
	agentIDs := make([]string, len(configs))
	errs := make(chan error, len(configs))

	for i, cfg := range configs {
		go func(idx int, config SpawnAgentConfig) {
			agent, err := ai.SpawnAgent(ctx, config, parentID)
			if err != nil {
				errs <- err
				return
			}
			agentIDs[idx] = agent.ID
			
			// Send initial instructions
			if err := ai.SendMessage(agent.ID, config.Instructions, false); err != nil {
				errs <- err
				return
			}
			errs <- nil
		}(i, cfg)
	}

	// Wait for all spawns to complete
	for range configs {
		if err := <-errs; err != nil {
			return nil, err
		}
	}

	return agentIDs, nil
}

// WaitForAll waits for multiple agents to complete
func (ai *AgentIntegration) WaitForAll(ctx context.Context, agentIDs []string) ([]*AgentResult, error) {
	results := make([]*AgentResult, len(agentIDs))
	errs := make(chan error, len(agentIDs))

	for i, agentID := range agentIDs {
		go func(idx int, id string) {
			result, err := ai.WaitForResult(ctx, id, 0)
			if err != nil {
				errs <- err
				return
			}
			results[idx] = result
			errs <- nil
		}(i, agentID)
	}

	// Wait for all results
	for range agentIDs {
		if err := <-errs; err != nil {
			return nil, err
		}
	}

	return results, nil
}

// BroadcastMessage sends a message to all active agents
func (ai *AgentIntegration) BroadcastMessage(content string, interrupt bool) error {
	agents := ai.agentControl.GetActiveAgents()
	for _, agent := range agents {
		if err := ai.agentControl.SendMessage(agent.ID, content, interrupt); err != nil {
			return fmt.Errorf("failed to send message to agent %s: %w", agent.ID, err)
		}
	}
	return nil
}

// GetAgentByID finds an agent by ID
func (ai *AgentIntegration) GetAgentByID(agentID string) (*AgentInfo, error) {
	return ai.agentControl.GetAgent(agentID)
}

// GetRootAgent returns the root agent
func (ai *AgentIntegration) GetRootAgent() (*AgentInfo, error) {
	rootID := ai.agentControl.GetRootAgentID()
	if rootID == "" {
		return nil, fmt.Errorf("no root agent")
	}
	return ai.agentControl.GetAgent(rootID)
}

// HasRootAgent checks if a root agent exists
func (ai *AgentIntegration) HasRootAgent() bool {
	return ai.agentControl.GetRootAgentID() != ""
}

// Reset resets the agent control system
func (ai *AgentIntegration) Reset() {
	ai.mu.Lock()
	defer ai.mu.Unlock()
	ai.agentControl = NewAgentControl(ai.maxDepth, ai.maxConcurrent)
	ai.sessions = make(map[string]*engine.SessionTracker)
}

// GetProvider returns a provider for the agent
func (ai *AgentIntegration) GetProvider(agentID string) (provider.ModelProvider, error) {
	// This would return the appropriate provider for the agent
	// For now, return the default provider from config
	providerFactory := provider.NewProviderFactory()
	return providerFactory.CreateProvider(
		provider.ProviderType(ai.config.Model.Provider),
		getProviderBaseURL(ai.config),
		getProviderAPIKey(ai.config),
		ai.config.Model.Name,
	)
}

func getProviderBaseURL(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "ollama":
		if cfg.Providers.Ollama != nil {
			return cfg.Providers.Ollama.BaseURL
		}
		return "http://localhost:11434"
	case "openai", "universal":
		if cfg.Providers.OpenAI != nil {
			return cfg.Providers.OpenAI.BaseURL
		}
		if cfg.Providers.Universal != nil {
			return cfg.Providers.Universal.BaseURL
		}
		return "https://api.openai.com/v1"
	case "vllm":
		if cfg.Providers.VLLM != nil {
			return cfg.Providers.VLLM.BaseURL
		}
		return "http://localhost:8000/v1"
	case "lmstudio":
		if cfg.Providers.LMStudio != nil {
			return cfg.Providers.LMStudio.BaseURL
		}
		return "http://localhost:1234/v1"
	default:
		return "http://localhost:11434"
	}
}

func getProviderAPIKey(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "openai", "vllm", "universal":
		if cfg.Providers.OpenAI != nil && cfg.Providers.OpenAI.APIKey != "" {
			return cfg.Providers.OpenAI.APIKey
		}
		if cfg.Providers.Universal != nil && cfg.Providers.Universal.APIKey != "" {
			return cfg.Providers.Universal.APIKey
		}
		return ""
	default:
		return ""
	}
}
