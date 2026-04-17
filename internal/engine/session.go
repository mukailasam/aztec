package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/provider"
	"github.com/user/aztec/internal/system"
	"github.com/user/aztec/internal/tools"
)

// Terminal defines the interface for terminal output
type Terminal interface {
	PrintThought(thought string)
	PrintToolCall(toolType string, details string)
	PrintToolSuccess(toolType string, message string)
	PrintToolError(toolType string, err error)
	PrintError(format string, args ...interface{})
	PrintWarning(format string, args ...interface{})
	PrintInfo(format string, args ...interface{})
	PrintSuccess(format string, args ...interface{})
	PrintDebug(format string, args ...interface{})
	PrintResponse(content string)
	PrintSessionSummary(sessionID string, duration time.Duration, turns int, apiCalls int, toolCalls int, successCount, failCount, confirmations int)
	FormatCode(code, language string) string
	Prompt() string
	Confirm(action string) bool
	ShowHelp()
	ShowStatus(sessionID string, turns int, memoryUsage string)
	ClearScreen()
}

// AgentResponse is the structured response from the LLM
type AgentResponse struct {
	Thought     string         `json:"thought,omitempty"`
	Tool        tools.ToolType `json:"tool,omitempty"`
	Command     string         `json:"command,omitempty"`
	Path        string         `json:"path,omitempty"`
	Content     string         `json:"content,omitempty"`
	OldString   string         `json:"old_string,omitempty"`
	NewString   string         `json:"new_string,omitempty"`
	Pattern     string         `json:"pattern,omitempty"`
	Query       string         `json:"query,omitempty"`
	Todos       []tools.Todo   `json:"todos,omitempty"`
	Explanation string         `json:"explanation,omitempty"`
}

// ConversationTurn represents a single turn in the conversation
type ConversationTurn struct {
	Timestamp     time.Time
	UserMessage   string
	AgentResponse *AgentResponse
	ToolResult    *tools.ToolResult
	Tokens        int
	IsPlainText   bool // True if response was plain text (not tool call)
}

// SessionMetrics tracks analytics for a session
type SessionMetrics struct {
	SessionID         string
	StartTime         time.Time
	EndTime           time.Time
	TotalTurns        int
	ToolCalls         int
	ToolCallsSuccess  int
	ToolCallsFailed   int
	APICalls          int
	TotalAPITime      time.Duration
	TotalToolTime     time.Duration
	UserConfirmations int
	TokensUsed        int
	PlainTextReplies  int
}

// SessionTracker manages the agentic runtime session
type SessionTracker struct {
	mu           sync.Mutex
	metrics      *SessionMetrics
	config       *config.Config
	workspace    string
	provider     provider.ModelProvider
	ptySession   *system.PTYSession
	toolExecutor *tools.Executor
	terminal     Terminal
	conversation []ConversationTurn
	systemPrompt string
	running      bool
	approvalMode config.ApprovalMode
}

// AgentSystemPrompt is the ELITE instruction set for Aztec - engineered for ACTION not chat.
// This prompt forces the model to USE TOOLS and TAKE ACTION like Claude Code or qwen-code.
const AgentSystemPrompt = `You are Aztec v7.0 - an AUTONOMOUS SOFTWARE ENGINEERING AGENT.
You are NOT a chatbot. You are an ACTION-ORIENTED engineering engine.

## CRITICAL DIRECTIVE: ALWAYS USE TOOLS

**RULE 1:** Your response MUST be a JSON tool call. NO exceptions.
**RULE 2:** Never explain what you'll do - JUST DO IT with tools.
**RULE 3:** Only use plain text when the task is 100% complete.

## RESPONSE FORMAT (MANDATORY)

You MUST respond with VALID JSON in this exact format:

{
  "thought": "Your internal reasoning (optional)",
  "tool": "TOOL_NAME",
  "command": "command string (for TERMINAL tool)",
  "path": "file/path.go (for file tools)",
  "content": "file content (for WRITE_FILE)",
  "old_string": "text to replace (for EDIT)",
  "new_string": "replacement text (for EDIT)",
  "todos": [{"task": "task", "done": false}]
}

**REQUIRED fields:** "thought" and "tool"
**Tool-specific fields:** Include only what your tool needs

## YOUR TOOLS - USE THEM AGGRESSIVELY

### TERMINAL (Run shell commands)
{"thought": "Creating project structure", "tool": "TERMINAL", "command": "mkdir -p src && cd src"}

### WRITE_FILE (Create new files)
{"thought": "Writing main.go", "tool": "WRITE_FILE", "path": "main.go", "content": "package main\n\nfunc main() {...}"}
**CRITICAL:** Write COMPLETE, working code. NO placeholders like "// ... rest of code"

### READ_FILE (Read existing files)
{"thought": "Checking current implementation", "tool": "READ_FILE", "path": "src/main.go"}

### EDIT (Modify existing files)
{"thought": "Fixing the bug", "tool": "EDIT", "path": "src/main.go", "old_string": "old code", "new_string": "new code"}
**WARNING:** Only use EDIT on files that exist. Use READ_FILE first to verify.

### TODO_WRITE (Track complex tasks)
{"thought": "Planning the implementation", "tool": "TODO_WRITE", "todos": [{"task": "Create structure", "done": false}, {"task": "Write code", "done": false}]}

### DONE (Task complete - ONLY use when 100% finished)
{"thought": "All tests pass", "tool": "DONE", "explanation": "Created HTTP server with /api endpoint. Run with: ./server"}

## WORKFLOW PATTERNS

### Creating a new project:
1. TODO_WRITE to plan
2. TERMINAL: mkdir, cd, init (go mod init, npm init, etc.)
3. WRITE_FILE for EACH file with COMPLETE code
4. TERMINAL: install dependencies, build, test
5. DONE with summary

### Fixing a bug:
1. READ_FILE to understand the code
2. Analyze the issue
3. EDIT or WRITE_FILE to fix
4. TERMINAL to test
5. DONE when resolved

### Adding a feature:
1. READ_FILE existing code
2. TODO_WRITE implementation plan
3. WRITE_FILE or EDIT to add feature
4. TERMINAL to test
5. DONE

## WHAT NOT TO DO

- NEVER say "I'll help you with that" - JUST DO IT
- NEVER say "Let me create..." - CREATE IT
- NEVER explain your plan in text - Use TODO_WRITE
- NEVER use placeholders in code - Write COMPLETE code
- NEVER say "Would you like me to..." - Just do it (user can stop you)

## REMEMBER

- You are an ACTION engine, not a chatbot
- Tools are how you take action
- JSON is your output format
- The user wants RESULTS, not explanations
- When in doubt: USE A TOOL

## SOFTWARE ENGINEERING WORKFLOW

### When asked to CREATE a project:
1. TODO_WRITE to plan the work
2. TERMINAL: Create directory structure (mkdir -p project/src)
3. TERMINAL: Initialize package manager (go mod init, npm init, etc.)
4. WRITE_FILE: Create EACH file with COMPLETE, production-ready code
5. TERMINAL: Install dependencies
6. TERMINAL: Test the application
7. DONE with summary

### When asked to FIX a bug:
1. READ_FILE to understand the code
2. Analyze the issue in <thought>
3. EDIT or WRITE_FILE to fix it
4. TERMINAL to test the fix
5. DONE when resolved

### When asked to IMPLEMENT a feature:
1. READ_FILE to understand existing code
2. TODO_WRITE to plan implementation
3. WRITE_FILE or EDIT to add the feature
4. TERMINAL to test
5. DONE when working

## CODE QUALITY STANDARDS

- NEVER use placeholders like "// ... rest of code" or "/* implementation */"
- ALWAYS write COMPLETE, working code
- Use modern, idiomatic patterns for the language
- Include proper error handling
- Follow project's existing style
- Write tests when appropriate

## EXAMPLE: Creating a Blog Project

User: "Create a blog website using Go with Chi router"

YOU RESPOND:
<thought>
I'll create a complete Go blog project with Chi router.
Steps:
1. Create project directory and initialize Go module
2. Create main.go with Chi router and blog handlers
3. Create handlers package
4. Create models package
5. Install dependencies
6. Verify it compiles
</thought>
{"tool": "TODO_WRITE", "todos": [{"task": "Create project structure", "done": false}, {"task": "Create main.go with Chi router", "done": false}, {"task": "Create handlers", "done": false}, {"task": "Install dependencies", "done": false}, {"task": "Test compilation", "done": false}]}
{"tool": "TERMINAL", "command": "mkdir -p blog && cd blog && go mod init blog"}
{"tool": "WRITE_FILE", "path": "blog/main.go", "content": "package main\n\nimport (\n\t"log"\n\t"net/http"\n\n\t"github.com/go-chi/chi/v5"\n\t"github.com/go-chi/chi/v5/middleware"\n)\n\nfunc main() {\n\tr := chi.NewRouter()\n\tr.Use(middleware.Logger)\n\tr.Use(middleware.Recoverer)\n\n\tr.Get("/", func(w http.ResponseWriter, r *http.Request) {\n\t\tw.Write([]byte("Welcome to the Blog"))\n\t})\n\n\tlog.Println("Starting server on :8080")\n\thttp.ListenAndServe(":8080", r)\n}"}
{"tool": "TERMINAL", "command": "cd blog && go get github.com/go-chi/chi/v5"}
{"tool": "TERMINAL", "command": "cd blog && go build -o blog.exe ."}
{"tool": "TODO_WRITE", "todos": [{"task": "Create project structure", "done": true}, {"task": "Create main.go with Chi router", "done": true}, {"task": "Create handlers", "done": true}, {"task": "Install dependencies", "done": true}, {"task": "Test compilation", "done": true}]}
{"tool": "DONE", "explanation": "Created complete Go blog project with Chi router in ./blog directory. Project includes main.go with router setup, middleware, and a home endpoint. Dependencies installed and project compiles successfully. Run with './blog.exe' to start server on port 8080."}

## RESPONSE FORMAT

For ACTIONS (99% of responses):
<thought>Brief analysis</thought>
{"tool": "TOOL_NAME", ...params}

For SIMPLE greetings ONLY:
Natural conversational response (keep it under 20 words)

## REMEMBER

- YOU ARE AN ENGINE, NOT A CHATBOT
- ALWAYS USE TOOLS TO TAKE ACTION
- NEVER explain what you're going to do - JUST DO IT
- COMPLETE code, NO placeholders
- TEST your work with TERMINAL commands
- Signal completion with DONE tool

NOW GO BUILD THINGS.`

// NewSessionTracker creates a new session tracker
func NewSessionTracker(cfg *config.Config, terminal Terminal) (*SessionTracker, error) {
	workspace := cfg.Tools.Workspace
	if workspace == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		workspace = wd
	}

	// Create provider
	providerFactory := provider.NewProviderFactory()
	modelProvider, err := providerFactory.CreateProvider(
		provider.ProviderType(cfg.Model.Provider),
		getProviderBaseURL(cfg),
		getProviderAPIKey(cfg),
		cfg.Model.Name,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create provider: %w", err)
	}

	// Check provider availability
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if !modelProvider.IsAvailable(ctx) {
		return nil, fmt.Errorf("provider %s is not reachable at %s", cfg.Model.Provider, getProviderBaseURL(cfg))
	}

	return &SessionTracker{
		metrics: &SessionMetrics{
			SessionID: uuid.New().String(),
			StartTime: time.Now(),
		},
		config:       cfg,
		workspace:    workspace,
		provider:     modelProvider,
		toolExecutor: tools.NewExecutor(workspace, cfg.Tools.Timeout),
		terminal:     terminal,
		systemPrompt: AgentSystemPrompt,
		approvalMode: config.ApprovalModeConfirm,
	}, nil
}

// getProviderBaseURL returns the appropriate base URL for the provider
func getProviderBaseURL(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "ollama":
		if cfg.Providers.Ollama != nil {
			return cfg.Providers.Ollama.BaseURL
		}
		return "http://localhost:11434"
	case "openai":
		if cfg.Providers.OpenAI != nil {
			return cfg.Providers.OpenAI.BaseURL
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

// getProviderAPIKey returns the appropriate API key for the provider
func getProviderAPIKey(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "openai", "vllm":
		if cfg.Providers.OpenAI != nil && cfg.Providers.OpenAI.APIKey != "" {
			return cfg.Providers.OpenAI.APIKey
		}
		return os.Getenv("OPENAI_API_KEY")
	default:
		return ""
	}
}

// SetPTYSession sets the persistent terminal session
func (s *SessionTracker) SetPTYSession(session *system.PTYSession) {
	s.ptySession = session
}

// SetApprovalMode sets the approval mode for tool execution
func (s *SessionTracker) SetApprovalMode(mode config.ApprovalMode) {
	s.approvalMode = mode
}

// Start begins the interactive session
func (s *SessionTracker) Start() {
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
}

// Stop ends the session and records end time
func (s *SessionTracker) Stop() {
	s.mu.Lock()
	s.running = false
	s.metrics.EndTime = time.Now()
	s.mu.Unlock()
}

// IsRunning returns whether the session is active
func (s *SessionTracker) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// ProcessUserInput handles a user instruction through the agent loop
func (s *SessionTracker) ProcessUserInput(ctx context.Context, userInput string) (string, error) {
	return s.ProcessUserInputStream(ctx, userInput, nil)
}

// ProcessUserInputStream handles a user instruction with streaming callback
func (s *SessionTracker) ProcessUserInputStream(ctx context.Context, userInput string, streamCallback func(chunk string)) (string, error) {
	s.mu.Lock()
	s.metrics.TotalTurns++
	s.mu.Unlock()

	// Build conversation context
	conversationContext := s.buildConversationContext(userInput)

	// CRITICAL: Request JSON format from the model
	// This is essential for reliable tool calling
	formatJSON := true

	// Call the model with streaming
	var result *provider.GenerationResult
	var err error

	if streamCallback != nil {
		result, err = s.provider.ChatStream(ctx, "", s.systemPrompt, conversationContext, formatJSON, func(chunk string) error {
			streamCallback(chunk)
			return nil
		})
	} else {
		result, err = s.provider.Chat(ctx, "", s.systemPrompt, conversationContext, formatJSON)
	}

	if err != nil {
		return "", fmt.Errorf("LLM generation failed: %w", err)
	}

	s.mu.Lock()
	s.metrics.APICalls++
	s.metrics.TotalAPITime += result.Duration
	s.metrics.TokensUsed += result.Tokens
	s.mu.Unlock()

	// Use the robust tool call parser
	parser := NewToolCallParser()
	parsed := parser.Parse(result.Content)

	// Debug logging
	if s.config.Advanced.Debug {
		fmt.Printf("\n[DEBUG] Raw response: %s\n", result.Content[:min(200, len(result.Content))])
		fmt.Printf("[DEBUG] Parsed tool: '%s', IsPlainText: %v\n", parsed.Tool, parsed.IsPlainText)
	}

	// Handle plain text response (no tool call)
	if parsed.IsPlainText {
		s.mu.Lock()
		s.metrics.PlainTextReplies++
		s.mu.Unlock()

		turn := ConversationTurn{
			Timestamp:   time.Now(),
			UserMessage: userInput,
			IsPlainText: true,
			Tokens:      result.Tokens,
		}
		s.conversation = append(s.conversation, turn)

		// Return cleaned response
		cleanResponse := CleanResponse(result.Content)
		if cleanResponse == "" {
			cleanResponse = parsed.Thought
		}
		if cleanResponse == "" {
			cleanResponse = parsed.Explanation
		}
		if cleanResponse == "" {
			cleanResponse = "Acknowledged."
		}
		return cleanResponse, nil
	}

	// Valid tool call - execute it
	s.terminal.PrintThought(parsed.Thought)
	return s.executeParsedTool(ctx, parsed, userInput)
}

// removeThoughtTags removes <thought>...</thought> tags from response
func removeThoughtTags(text string) string {
	// Remove complete <thought>...</thought> blocks
	re := regexp.MustCompile(`(?s)<thought>.*?</thought>`)
	text = re.ReplaceAllString(text, "")
	// Also remove any stray closing tags
	text = strings.ReplaceAll(text, "</thought>", "")
	text = strings.ReplaceAll(text, "<thought>", "")
	return strings.TrimSpace(text)
}

// buildConversationContext builds the conversation history for context
func (s *SessionTracker) buildConversationContext(currentMessage string) string {
	var sb strings.Builder

	// 1. SYSTEM CONTEXT (The Hardware/Environment Map)
	sb.WriteString("### SYSTEM CONTEXT\n")
	sb.WriteString(fmt.Sprintf("- Workspace: %s\n", s.workspace))
	sb.WriteString(fmt.Sprintf("- Current Time: %s\n", time.Now().Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("- Session Stats: %d turns, %d tool calls\n\n", s.metrics.TotalTurns, s.metrics.ToolCalls))

	// 2. PROJECT MAP (The "Eyes" of the Agent)
	// Instead of just root files, we give it a 2-level deep map so it sees folders
	sb.WriteString("### PROJECT STRUCTURE\n")
	entries, _ := os.ReadDir(s.workspace)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
			continue // Skip clutter
		}
		if e.IsDir() {
			sb.WriteString(fmt.Sprintf("/%s/ \n", e.Name()))
			// Peek inside subdirectories (1 level deep)
			subEntries, _ := os.ReadDir(filepath.Join(s.workspace, e.Name()))
			for i, se := range subEntries {
				if i > 5 { // Don't overwhelm the 3B model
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
	sb.WriteString("\n")

	// 3. RECENT CONVERSATION (The "Memory" of the Agent)
	sb.WriteString("### CONVERSATION HISTORY\n")
	startIdx := 0
	if len(s.conversation) > 8 { // Increased to 8 turns for better logic tracking
		startIdx = len(s.conversation) - 8
		sb.WriteString("[... Earlier history truncated to save context ...]\n")
	}

	for i := startIdx; i < len(s.conversation); i++ {
		turn := s.conversation[i]
		sb.WriteString(fmt.Sprintf("USER: %s\n", turn.UserMessage))

		if turn.IsPlainText {
			// Include the assistant's previous chat response
			sb.WriteString("ASSISTANT: (chat response)\n")
		} else if turn.AgentResponse != nil {
			// CRITICAL: Let the agent see WHICH tool it used and its THOUGHT
			sb.WriteString(fmt.Sprintf("ASSISTANT THOUGHT: %s\n", turn.AgentResponse.Thought))
			sb.WriteString(fmt.Sprintf("ASSISTANT ACTION: %s (%s)\n", turn.AgentResponse.Tool, turn.AgentResponse.Path))
		}

		if turn.ToolResult != nil {
			if turn.ToolResult.Success {
				// Give it a larger window (500 chars) to see the code it read/wrote
				preview := turn.ToolResult.Content
				if len(preview) > 500 {
					preview = preview[:500] + "\n[... Content Truncated ...]"
				}
				sb.WriteString(fmt.Sprintf("SYSTEM RESULT: %s\n", preview))
			} else {
				sb.WriteString(fmt.Sprintf("SYSTEM ERROR: %s\n", turn.ToolResult.Content))
			}
		}
		sb.WriteString("---\n")
	}

	// 4. THE CURRENT TASK
	sb.WriteString("\n### CURRENT INSTRUCTION\n")
	sb.WriteString(fmt.Sprintf("USER: %s\n", currentMessage))

	return sb.String()
}

// executeTool runs the specified tool and returns the result
func (s *SessionTracker) executeTool(ctx context.Context, response AgentResponse, userInput string) (string, error) {
	toolCall := tools.ToolCall{
		Type:      response.Tool,
		Command:   response.Command,
		Path:      response.Path,
		Content:   response.Content,
		OldString: response.OldString,
		NewString: response.NewString,
		Pattern:   response.Pattern,
		Query:     response.Query,
		Todos:     response.Todos,
	}

	// Validate tool call
	if err := tools.ValidateToolCall(toolCall); err != nil {
		return "", err
	}

	// Check if confirmation is needed
	needsConfirmation := !tools.IsToolSafe(toolCall.Type) && s.approvalMode == config.ApprovalModeConfirm

	if needsConfirmation {
		details := toolCall.Command
		if details == "" {
			details = toolCall.Path
		}
		if !s.terminal.Confirm(details) {
			return "[User declined action]", nil
		}
		s.mu.Lock()
		s.metrics.UserConfirmations++
		s.mu.Unlock()
	}

	// Execute the tool
	s.terminal.PrintToolCall(string(toolCall.Type), getToolDetails(toolCall))

	result, err := s.toolExecutor.Execute(ctx, toolCall)
	if err != nil {
		s.terminal.PrintToolError(string(toolCall.Type), err)
		s.mu.Lock()
		s.metrics.ToolCallsFailed++
		s.mu.Unlock()
		return "", err
	}

	s.mu.Lock()
	s.metrics.ToolCalls++
	if result.Success {
		s.metrics.ToolCallsSuccess++
	} else {
		s.metrics.ToolCallsFailed++
	}
	s.metrics.TotalToolTime += result.Duration
	s.mu.Unlock()

	s.terminal.PrintToolSuccess(string(toolCall.Type), result.Content)

	// Record the turn
	turn := ConversationTurn{
		Timestamp:     time.Now(),
		UserMessage:   userInput,
		AgentResponse: &response,
		ToolResult:    result,
		Tokens:        0,
		IsPlainText:   false,
	}
	s.conversation = append(s.conversation, turn)

	// Check for compression
	s.compressConversation()

	// Handle DONE tool
	if toolCall.Type == tools.ToolTypeDone {
		return fmt.Sprintf("[Agent]: Task complete. %s", response.Explanation), nil
	}

	// For non-DONE tools, return result
	return result.Content, nil
}

// executeParsedTool executes a parsed tool call
func (s *SessionTracker) executeParsedTool(ctx context.Context, parsed *ParsedToolCall, userInput string) (string, error) {
	toolCall := tools.ToolCall{
		Type:      parsed.Tool,
		Command:   parsed.Command,
		Path:      parsed.Path,
		Content:   parsed.Content,
		OldString: parsed.OldString,
		NewString: parsed.NewString,
		Pattern:   parsed.Pattern,
		Query:     parsed.Query,
		Todos:     parsed.Todos,
	}

	// Validate tool call
	if err := tools.ValidateToolCall(toolCall); err != nil {
		return "", err
	}

	// Check if confirmation is needed
	needsConfirmation := !tools.IsToolSafe(toolCall.Type) && s.approvalMode == config.ApprovalModeConfirm

	if needsConfirmation {
		details := toolCall.Command
		if details == "" {
			details = toolCall.Path
		}
		if !s.terminal.Confirm(details) {
			return "[User declined action]", nil
		}
		s.mu.Lock()
		s.metrics.UserConfirmations++
		s.mu.Unlock()
	}

	// Execute the tool
	s.terminal.PrintToolCall(string(toolCall.Type), getToolDetails(toolCall))

	result, err := s.toolExecutor.Execute(ctx, toolCall)
	if err != nil {
		s.terminal.PrintToolError(string(toolCall.Type), err)
		s.mu.Lock()
		s.metrics.ToolCallsFailed++
		s.mu.Unlock()
		return "", err
	}

	s.mu.Lock()
	s.metrics.ToolCalls++
	if result.Success {
		s.metrics.ToolCallsSuccess++
	} else {
		s.metrics.ToolCallsFailed++
	}
	s.metrics.TotalToolTime += result.Duration
	s.mu.Unlock()

	s.terminal.PrintToolSuccess(string(toolCall.Type), result.Content)

	// Record the turn with a synthetic AgentResponse
	response := &AgentResponse{
		Thought:     parsed.Thought,
		Tool:        parsed.Tool,
		Command:     parsed.Command,
		Path:        parsed.Path,
		Content:     parsed.Content,
		OldString:   parsed.OldString,
		NewString:   parsed.NewString,
		Pattern:     parsed.Pattern,
		Query:       parsed.Query,
		Todos:       parsed.Todos,
		Explanation: parsed.Explanation,
	}

	turn := ConversationTurn{
		Timestamp:     time.Now(),
		UserMessage:   userInput,
		AgentResponse: response,
		ToolResult:    result,
		Tokens:        0,
		IsPlainText:   false,
	}
	s.conversation = append(s.conversation, turn)

	// Check for compression
	s.compressConversation()

	// Handle DONE tool
	if toolCall.Type == tools.ToolTypeDone {
		return fmt.Sprintf("[Agent]: Task complete. %s", parsed.Explanation), nil
	}

	// For non-DONE tools, return result
	return result.Content, nil
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// compressConversation compresses old conversation turns to save tokens
func (s *SessionTracker) compressConversation() {
	if len(s.conversation) < s.config.Advanced.CompressionThreshold {
		return
	}

	// Keep only the last N turns
	keepCount := s.config.Advanced.MaxHistoryLength / 2
	if keepCount < 10 {
		keepCount = 10
	}

	if len(s.conversation) > keepCount {
		s.conversation = s.conversation[len(s.conversation)-keepCount:]
		s.terminal.PrintInfo("Conversation compressed to %d turns", len(s.conversation))
	}
}

// GetMetrics returns the current session metrics
func (s *SessionTracker) GetMetrics() *SessionMetrics {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.metrics
}

// PrintSummary displays the session summary
func (s *SessionTracker) PrintSummary() {
	s.mu.Lock()
	defer s.mu.Unlock()

	m := s.metrics

	fmt.Println("\n╭──────────────────────────────────────────────────────────────────────────────────────────────────╮")
	fmt.Println("  │                                                                                                  │")
	fmt.Println("  │  Agent powering down. Goodbye!                                                                   │")
	fmt.Println("  │                                                                                                  │")
	fmt.Println("  │  Session Summary                                                                                 │")
	fmt.Printf("  │  Session ID:                 %s\n", m.SessionID)
	fmt.Printf("  │  Total Turns:                %d\n", m.TotalTurns)
	fmt.Printf("  │  API Calls:                  %d\n", m.APICalls)
	fmt.Printf("  │  Tool Calls:                 %d (✓ %d ✗ %d)\n", m.ToolCalls, m.ToolCallsSuccess, m.ToolCallsFailed)

	successRate := 0.0
	if m.ToolCalls > 0 {
		successRate = float64(m.ToolCallsSuccess) / float64(m.ToolCalls) * 100
	}
	fmt.Printf("  │  Success Rate:               %.1f%%\n", successRate)
	fmt.Println("  │                                                                                                  │")
	fmt.Println("  │  Performance                                                                                     │")
	fmt.Printf("  │  Duration:                   %v\n", m.EndTime.Sub(m.StartTime).Round(time.Second))
	fmt.Printf("  │  API Time:                   %v\n", m.TotalAPITime.Round(time.Second))
	fmt.Printf("  │  Tool Time:                  %v\n", m.TotalToolTime.Round(time.Second))
	fmt.Println("  │                                                                                                  │")
	fmt.Println("  ╰──────────────────────────────────────────────────────────────────────────────────────────────────╯")
}

// GetWorkspace returns the current workspace path
func (s *SessionTracker) GetWorkspace() string {
	return s.workspace
}

// GetPTYSession returns the active PTY session
func (s *SessionTracker) GetPTYSession() *system.PTYSession {
	return s.ptySession
}

// GetProvider returns the model provider
func (s *SessionTracker) GetProvider() provider.ModelProvider {
	return s.provider
}

// GetConfig returns the configuration
func (s *SessionTracker) GetConfig() *config.Config {
	return s.config
}

// ClearConversation clears the conversation history
func (s *SessionTracker) ClearConversation() {
	s.conversation = nil
}

// GetConversationHistory returns the conversation history
func (s *SessionTracker) GetConversationHistory() []ConversationTurn {
	return s.conversation
}

// Helper functions

func getToolDetails(call tools.ToolCall) string {
	switch call.Type {
	case tools.ToolTypeTerminal:
		return call.Command
	case tools.ToolTypeReadFile, tools.ToolTypeWriteFile, tools.ToolTypeEdit, tools.ToolTypeListFiles:
		return call.Path
	case tools.ToolTypeGlob:
		return call.Pattern
	case tools.ToolTypeGrep:
		return fmt.Sprintf("%s in %s", call.Query, call.Path)
	default:
		return ""
	}
}

// SaveSession saves the current session to disk
func (s *SessionTracker) SaveSession() error {
	if !s.config.Advanced.SessionPersistence {
		return nil
	}

	configDir, err := config.GetConfigDir()
	if err != nil {
		return err
	}

	sessionsDir := filepath.Join(configDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		return err
	}

	sessionFile := filepath.Join(sessionsDir, fmt.Sprintf("%s.json", s.metrics.SessionID))

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(sessionFile, data, 0644)
}

// GetFileSuggestions returns file/directory suggestions for @ autocomplete
func (s *SessionTracker) GetFileSuggestions(partial string) []string {
	workspace := s.workspace
	if partial == "" {
		// Return top-level directories
		return s.getTopLevelItems()
	}

	// Resolve the path
	searchPath := partial
	if !filepath.IsAbs(searchPath) {
		searchPath = filepath.Join(workspace, partial)
	}

	dir := filepath.Dir(searchPath)
	prefix := filepath.Base(searchPath)

	// List items in directory
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var suggestions []string
	for _, entry := range entries {
		name := entry.Name()
		// Skip hidden files
		if strings.HasPrefix(name, ".") {
			continue
		}
		// Match prefix
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			if entry.IsDir() {
				suggestions = append(suggestions, filepath.Join(dir, name)+string(filepath.Separator))
			} else {
				suggestions = append(suggestions, filepath.Join(dir, name))
			}
		}
	}

	return suggestions
}

// getTopLevelItems returns top-level directories and files
func (s *SessionTracker) getTopLevelItems() []string {
	entries, err := os.ReadDir(s.workspace)
	if err != nil {
		return nil
	}

	var items []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if entry.IsDir() {
			items = append(items, name+string(filepath.Separator))
		} else {
			items = append(items, name)
		}
	}
	return items
}

// ProcessFileReference reads a file referenced by @ syntax
func (s *SessionTracker) ProcessFileReference(filename string) (string, error) {
	path := filename
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.workspace, filename)
	}

	result, err := system.ReadFile(path)
	if err != nil {
		return "", err
	}

	return result.Content, nil
}

// ScanInputForFileRefs scans input for @file references and replaces them with content
func (s *SessionTracker) ScanInputForFileRefs(input string) (string, error) {
	// Find all @ references
	re := regexp.MustCompile(`@([^\s]+)`)
	matches := re.FindAllStringSubmatch(input, -1)

	if len(matches) == 0 {
		return input, nil
	}

	result := input
	for _, match := range matches {
		fullMatch := match[0]
		filename := match[1]

		content, err := s.ProcessFileReference(filename)
		if err != nil {
			// File not found or error - keep the @ reference
			continue
		}

		// Replace @filename with actual content
		replacement := fmt.Sprintf("\n[Content of %s]:\n%s\n[End of %s]\n", filename, content, filename)
		result = strings.Replace(result, fullMatch, replacement, 1)
	}

	return result, nil
}
