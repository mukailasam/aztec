// Package handlers provides agent-related tool handlers.
package handlers

import (
	"context"
	"encoding/json"

	"github.com/invopop/jsonschema"
	"github.com/user/aztec/internal/core"
	"github.com/user/aztec/internal/tools"
)

// SpawnAgentHandler handles spawn_agent tool execution
type SpawnAgentHandler struct {
	agentControl *core.AgentControl
}

// NewSpawnAgentHandler creates a new spawn agent handler
func NewSpawnAgentHandler(ac *core.AgentControl) *SpawnAgentHandler {
	return &SpawnAgentHandler{agentControl: ac}
}

// Name returns the tool name
func (h *SpawnAgentHandler) Name() string {
	return "SPAWN_AGENT"
}

// Description returns the tool description
func (h *SpawnAgentHandler) Description() string {
	return "Spawn a new sub-agent to work on a specific task"
}

// Parameters returns the JSON schema for parameters
func (h *SpawnAgentHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"role", "nickname", "instructions"},
	}
}

// Handle spawns a new agent
func (h *SpawnAgentHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	role, ok1 := params["role"].(string)
	nickname, ok2 := params["nickname"].(string)
	instructions, ok3 := params["instructions"].(string)

	if !ok1 || role == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "role parameter is required",
		}, nil
	}
	if !ok2 || nickname == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "nickname parameter is required",
		}, nil
	}
	if !ok3 || instructions == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "instructions parameter is required",
		}, nil
	}

	// Get current agent ID from context (if available)
	// For now, we'll spawn without a parent
	config := core.AgentConfig{
		Role:         role,
		Nickname:     nickname,
		Instructions: instructions,
	}

	agent, err := h.agentControl.SpawnAgent(config)
	if err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	// Return agent info as JSON
	result := map[string]string{
		"agent_id":   agent.ID,
		"nickname":   agent.Nickname,
		"role":       agent.Role,
		"status":     string(agent.Status),
		"message":    "Agent spawned successfully",
	}

	resultJSON, _ := json.Marshal(result)

	return &tools.ToolResult{
		Success: true,
		Content: string(resultJSON),
	}, nil
}

// NeedsApproval checks if spawning an agent requires approval
func (h *SpawnAgentHandler) NeedsApproval(params map[string]any) bool {
	return false // Agent spawning is generally safe
}

// IsReadOnly returns true if the tool doesn't modify external state
func (h *SpawnAgentHandler) IsReadOnly() bool {
	return false // Creates a new agent
}

// SendMessageHandler handles send_message tool execution
type SendMessageHandler struct {
	agentControl *core.AgentControl
}

// NewSendMessageHandler creates a new send message handler
func NewSendMessageHandler(ac *core.AgentControl) *SendMessageHandler {
	return &SendMessageHandler{agentControl: ac}
}

// Name returns the tool name
func (h *SendMessageHandler) Name() string {
	return "SEND_MESSAGE"
}

// Description returns the tool description
func (h *SendMessageHandler) Description() string {
	return "Send a message to another agent"
}

// Parameters returns the JSON schema for parameters
func (h *SendMessageHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"agent_id", "message"},
	}
}

// Handle sends a message to an agent
func (h *SendMessageHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	agentID, ok1 := params["agent_id"].(string)
	message, ok2 := params["message"].(string)
	interrupt, _ := params["interrupt"].(bool)

	if !ok1 || agentID == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "agent_id parameter is required",
		}, nil
	}
	if !ok2 || message == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "message parameter is required",
		}, nil
	}

	if err := h.agentControl.SendMessage(agentID, message, interrupt); err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	return &tools.ToolResult{
		Success: true,
		Content: "Message sent successfully",
	}, nil
}

// NeedsApproval checks if sending a message requires approval
func (h *SendMessageHandler) NeedsApproval(params map[string]any) bool {
	return false // Inter-agent communication is safe
}

// IsReadOnly returns true if the tool doesn't modify external state
func (h *SendMessageHandler) IsReadOnly() bool {
	return false // Modifies agent message queue
}

// AssignTaskHandler handles assign_task tool execution
type AssignTaskHandler struct {
	agentControl *core.AgentControl
}

// NewAssignTaskHandler creates a new assign task handler
func NewAssignTaskHandler(ac *core.AgentControl) *AssignTaskHandler {
	return &AssignTaskHandler{agentControl: ac}
}

// Name returns the tool name
func (h *AssignTaskHandler) Name() string {
	return "ASSIGN_TASK"
}

// Description returns the tool description
func (h *AssignTaskHandler) Description() string {
	return "Assign a task to a specific agent"
}

// Parameters returns the JSON schema for parameters
func (h *AssignTaskHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type: "object",
		Required: []string{"agent_id", "task"},
	}
}

// Handle assigns a task to an agent
func (h *AssignTaskHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	agentID, ok1 := params["agent_id"].(string)
	task, ok2 := params["task"].(string)

	if !ok1 || agentID == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "agent_id parameter is required",
		}, nil
	}
	if !ok2 || task == "" {
		return &tools.ToolResult{
			Success: false,
			Error:   "task parameter is required",
		}, nil
	}

	if err := h.agentControl.UpdateAgentTask(agentID, task); err != nil {
		return &tools.ToolResult{
			Success: false,
			Error:   err.Error(),
		}, nil
	}

	return &tools.ToolResult{
		Success: true,
		Content: "Task assigned successfully",
	}, nil
}

// NeedsApproval checks if assigning a task requires approval
func (h *AssignTaskHandler) NeedsApproval(params map[string]any) bool {
	return false // Task assignment is safe
}

// IsReadOnly returns true if the tool doesn't modify external state
func (h *AssignTaskHandler) IsReadOnly() bool {
	return false // Modifies agent state
}

// ListAgentsHandler handles list_agents tool execution
type ListAgentsHandler struct {
	agentControl *core.AgentControl
}

// NewListAgentsHandler creates a new list agents handler
func NewListAgentsHandler(ac *core.AgentControl) *ListAgentsHandler {
	return &ListAgentsHandler{agentControl: ac}
}

// Name returns the tool name
func (h *ListAgentsHandler) Name() string {
	return "LIST_AGENTS"
}

// Description returns the tool description
func (h *ListAgentsHandler) Description() string {
	return "List all active agents in the session"
}

// Parameters returns the JSON schema for parameters
func (h *ListAgentsHandler) Parameters() *jsonschema.Schema {
	return &jsonschema.Schema{
		Type:       "object",
		Required:   []string{},
	}
}

// Handle lists all agents
func (h *ListAgentsHandler) Handle(ctx context.Context, params map[string]any) (*tools.ToolResult, error) {
	agents := h.agentControl.GetAllAgents()

	if len(agents) == 0 {
		return &tools.ToolResult{
			Success: true,
			Content: "No active agents",
		}, nil
	}

	// Format agent list
	result := "Active Agents:\n\n"
	for _, agent := range agents {
		result += "- " + agent.Nickname + " (" + agent.Role + ")\n"
		result += "  ID: " + agent.ID + "\n"
		result += "  Status: " + string(agent.Status) + "\n"
		if agent.CurrentTask != "" {
			result += "  Task: " + agent.CurrentTask + "\n"
		}
		result += "\n"
	}

	return &tools.ToolResult{
		Success: true,
		Content: result,
	}, nil
}

// NeedsApproval checks if listing agents requires approval
func (h *ListAgentsHandler) NeedsApproval(params map[string]any) bool {
	return false // Read-only operation
}

// IsReadOnly returns true if the tool doesn't modify external state
func (h *ListAgentsHandler) IsReadOnly() bool {
	return true
}

// RegisterAgentTools registers all agent-related tool handlers
func RegisterAgentTools(registry *tools.ToolRegistry, ac *core.AgentControl) error {
	handlers := []tools.ToolHandler{
		NewSpawnAgentHandler(ac),
		NewSendMessageHandler(ac),
		NewAssignTaskHandler(ac),
		NewListAgentsHandler(ac),
	}

	for _, handler := range handlers {
		if err := registry.Register(handler); err != nil {
			return err
		}
	}

	return nil
}
