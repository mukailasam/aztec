package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/engine"
	"github.com/user/aztec/internal/session"
	"github.com/user/aztec/internal/system"
	"github.com/user/aztec/internal/tools"
	"github.com/user/aztec/internal/tui/components"
	"github.com/user/aztec/internal/tui/filesearch"
)

// Model represents the main TUI application
type Model struct {
	// Core state
	width       int
	height      int
	quitting    bool
	initialized bool

	// Configuration
	workspace string
	model     string
	provider  string
	cfg       *config.Config

	// Input
	input             string
	cursorPos         int
	showSuggestions   bool
	suggestions       []filesearch.SearchResult
	selectedSuggestion int
	commandMode       bool // For / commands

	// File search
	fileSearch *filesearch.FileSearch

	// Engine
	sessionTracker *engine.SessionTracker
	ptySession     *system.PTYSession
	engineCtx      context.Context
	engineCancel   context.CancelFunc

	// Agent state
	agentState     AgentState
	isThinking     bool
	thought        string
	elapsedTime    int
	startTime      time.Time
	loadingState   *LoadingState

	// Messages
	messages        []Message
	printedMessages int // Number of messages already printed to stdout
	response        string
	streamingResponse strings.Builder // For streaming responses

	// Tool display
	currentTool    *tools.ToolCall
	toolResult     *tools.ToolResult
	showShortcuts  bool
	viewportStart   int // For scrolling through history
}

// Message represents a chat message
type Message struct {
	Role      string
	Content   string
	Timestamp time.Time
}

// NewModel creates a new TUI model
func NewModel(workspace, modelName, providerName string, cfg *config.Config) *Model {
	return &Model{
		workspace:   workspace,
		model:       modelName,
		provider:    providerName,
		cfg:         cfg,
		messages:    make([]Message, 0),
		elapsedTime: 0,
	}
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	m.fileSearch = filesearch.NewFileSearch(m.workspace)
	m.loadingState = NewLoadingState()
	return func() tea.Msg {
		// Initialize file search
		err := m.fileSearch.Initialize()
		if err != nil {
			return fileSearchInitMsg{err: err}
		}
		
		// Initialize engine
		adapter := newTerminalAdapter(m)
		tracker, err := engine.NewSessionTracker(m.cfg, adapter)
		if err != nil {
			return engineInitMsg{err: err}
		}

		ptySession, err := system.NewPTYSession()
		if err != nil {
			return engineInitMsg{err: err}
		}
		tracker.SetPTYSession(ptySession)
		m.ptySession = ptySession
		tracker.Start()
		m.sessionTracker = tracker
		m.engineCtx, m.engineCancel = context.WithCancel(context.Background())

		return engineInitMsg{success: true}
	}
}

type fileSearchInitMsg struct{ err error }
type engineInitMsg struct{ success bool; err error }

type submitInputMsg struct {
	content string
}

type engineResponseMsg struct {
	content string
	err     error
}

type spinnerTickMsg struct {
	elapsed time.Time
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case fileSearchInitMsg:
		if msg.err == nil {
			m.initialized = true
		}
		return m, nil

	case engineInitMsg:
		if msg.success {
			m.initialized = true
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case submitInputMsg:
		return m.handleSubmit(msg.content)

	case engineResponseMsg:
		// Remove loading message
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == "loading" {
			m.messages = m.messages[:len(m.messages)-1]
		}
		
		if msg.err != nil {
			m.messages = append(m.messages, Message{
				Role:      "error",
				Content:   fmt.Sprintf("❌ Error: %v", msg.err),
				Timestamp: time.Now(),
			})
		} else if msg.content != "" {
			m.messages = append(m.messages, Message{
				Role:      "assistant",
				Content:   msg.content,
				Timestamp: time.Now(),
			})
		}
		m.isThinking = false
		m.agentState = StateComplete
		return m, nil

	case spinnerTickMsg:
		if m.isThinking && m.loadingState != nil {
			m.elapsedTime++
			m.loadingState.Update()
			// Continue the spinner animation
			return m, tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
				return spinnerTickMsg{elapsed: t}
			})
		}
		return m, nil
	}

	return m, nil
}

// handleKeyPress processes keyboard input
func (m *Model) handleKeyPress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC {
		m.quitting = true
		return m, tea.Quit
	}

	if m.showSuggestions {
		return m.handleSuggestionInput(msg)
	}

	switch msg.Type {
	case tea.KeyEnter:
		if strings.TrimSpace(m.input) != "" {
			content := m.input
			m.input = ""
			m.cursorPos = 0
			return m, func() tea.Msg {
				return submitInputMsg{content: content}
			}
		}

	case tea.KeyBackspace:
		if m.cursorPos > 0 {
			m.input = m.input[:m.cursorPos-1] + m.input[m.cursorPos:]
			m.cursorPos--
			m.checkForSuggestions()
		}

	case tea.KeyLeft:
		if m.cursorPos > 0 {
			m.cursorPos--
			m.checkForSuggestions()
		}

	case tea.KeyRight:
		if m.cursorPos < len(m.input) {
			m.cursorPos++
			m.checkForSuggestions()
		}

	case tea.KeyTab:
		if m.showSuggestions && len(m.suggestions) > 0 {
			m.autocompleteSuggestion()
		}

	case tea.KeyEsc:
		m.showSuggestions = false
		m.suggestions = nil

	case tea.KeyCtrlL:
		return m, tea.ClearScreen

	case tea.KeyRunes:
		if len(msg.Runes) == 1 {
			m.input = m.input[:m.cursorPos] + string(msg.Runes[0]) + m.input[m.cursorPos:]
			m.cursorPos++
			m.checkForSuggestions()
		}
	}

	return m, nil
}

func (m *Model) handleSuggestionInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyDown:
		m.selectedSuggestion++
		if m.selectedSuggestion >= len(m.suggestions) {
			m.selectedSuggestion = 0
		}
	case tea.KeyUp:
		m.selectedSuggestion--
		if m.selectedSuggestion < 0 {
			m.selectedSuggestion = len(m.suggestions) - 1
		}
	case tea.KeyRight:
		if m.selectedSuggestion >= 0 && m.selectedSuggestion < len(m.suggestions) {
			if m.suggestions[m.selectedSuggestion].IsDirectory {
				m.drillIntoDirectory()
			}
		}
	case tea.KeyTab, tea.KeyEnter:
		m.autocompleteSuggestion()
	}
	return m, nil
}

func (m *Model) checkForSuggestions() {
	if m.cursorPos <= 0 || m.cursorPos > len(m.input) {
		m.showSuggestions = false
		m.suggestions = nil
		return
	}
	
	inputBeforeCursor := m.input[:m.cursorPos]
	atIndex := strings.LastIndex(inputBeforeCursor, "@")

	if atIndex == -1 {
		m.showSuggestions = false
		m.suggestions = nil
		return
	}

	pattern := inputBeforeCursor[atIndex+1:]
	if strings.Contains(pattern, " ") {
		m.showSuggestions = false
		m.suggestions = nil
		return
	}

	m.showSuggestions = true
	m.selectedSuggestion = 0
	m.suggestions = m.fileSearch.GetCompletions(pattern)
}

func (m *Model) autocompleteSuggestion() {
	if m.selectedSuggestion < 0 || m.selectedSuggestion >= len(m.suggestions) {
		return
	}

	selected := m.suggestions[m.selectedSuggestion].Path
	inputBeforeCursor := m.input[:m.cursorPos]
	atIndex := strings.LastIndex(inputBeforeCursor, "@")

	if atIndex == -1 {
		return
	}

	m.input = m.input[:atIndex] + "@" + selected + m.input[m.cursorPos:]
	m.cursorPos = atIndex + 1 + len(selected)
	m.showSuggestions = false
	m.suggestions = nil
}

func (m *Model) drillIntoDirectory() {
	if m.selectedSuggestion < 0 || m.selectedSuggestion >= len(m.suggestions) {
		return
	}
	dir := m.suggestions[m.selectedSuggestion].Path
	m.suggestions = m.fileSearch.GetCompletions(dir + "/")
	m.selectedSuggestion = 0
}

func (m *Model) goToParentDirectory() {
	inputBeforeCursor := m.input[:m.cursorPos]
	atIndex := strings.LastIndex(inputBeforeCursor, "@")
	if atIndex == -1 {
		return
	}

	pattern := inputBeforeCursor[atIndex+1:]
	parentDir := pattern[:strings.LastIndexAny(pattern, "/\\")]

	if parentDir == "" {
		m.suggestions = m.fileSearch.GetCompletions("")
	} else {
		m.suggestions = m.fileSearch.GetCompletions(parentDir)
	}
	m.selectedSuggestion = 0
}

func (m *Model) handleSubmit(content string) (tea.Model, tea.Cmd) {
	// Handle slash commands
	if strings.HasPrefix(content, "/") {
		return m.handleCommand(content)
	}

	// Add user message
	m.messages = append(m.messages, Message{
		Role:      "user",
		Content:   components.UserMessage(content, m.width-4),
		Timestamp: time.Now(),
	})

	m.isThinking = true
	m.agentState = StateThinking
	m.startTime = time.Now()
	m.elapsedTime = 0
	m.thought = "Processing your request..."
	m.streamingResponse.Reset()
	if m.loadingState == nil {
		m.loadingState = NewLoadingState()
	} else {
		m.loadingState.Reset()
		m.loadingState.SetState("thinking")
	}

	// Add loading indicator message
	m.messages = append(m.messages, Message{
		Role:      "loading",
		Content:   "",
		Timestamp: time.Now(),
	})

	return m, tea.Batch(
		m.processWithEngine(content),
		tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
			return spinnerTickMsg{elapsed: t}
		}),
	)
}

// handleCommand handles slash commands
func (m *Model) handleCommand(content string) (tea.Model, tea.Cmd) {
	cmd := strings.TrimSpace(strings.TrimPrefix(content, "/"))
	
	switch cmd {
	case "help", "h":
		m.response = m.getHelpText()
		m.messages = append(m.messages, Message{
			Role:      "assistant",
			Content:   m.response,
			Timestamp: time.Now(),
		})
		return m, nil
		
	case "sessions", "s":
		return m.handleSessionsCommand()
		
	case "export":
		return m.handleExportCommand()
		
	case "clear", "c":
		m.messages = nil
		m.response = ""
		return m, tea.ClearScreen
		
	case "status":
		m.response = m.getStatusText()
		m.messages = append(m.messages, Message{
			Role:      "assistant",
			Content:   m.response,
			Timestamp: time.Now(),
		})
		return m, nil
		
	case "quit", "exit", "q":
		m.quitting = true
		return m, tea.Quit
		
	default:
		m.response = fmt.Sprintf("Unknown command: /%s\nType /help for available commands.", cmd)
		m.messages = append(m.messages, Message{
			Role:      "assistant",
			Content:   m.response,
			Timestamp: time.Now(),
		})
		return m, nil
	}
}

// getHelpText returns help text
func (m *Model) getHelpText() string {
	return `## Aztec Commands

**Session Management:**
  /sessions     - List saved sessions
  /export       - Export current session to markdown
  /clear        - Clear conversation history
  /status       - Show session statistics

**General:**
  /help         - Show this help message
  /quit         - Exit Aztec

**Controls:**
  @             - Trigger file autocomplete
  Tab           - Autocomplete selected file
  ↑/↓           - Navigate suggestions/history
  Ctrl+C        - Quit immediately`
}

// getStatusText returns session status
func (m *Model) getStatusText() string {
	if m.sessionTracker == nil {
		return "Session not initialized"
	}
	
	metrics := m.sessionTracker.GetMetrics()
	return fmt.Sprintf(`## Session Statistics

- **Session ID:** %s
- **Total Turns:** %d
- **Tool Calls:** %d (%d successful)
- **API Calls:** %d
- **Tokens Used:** %d
- **Duration:** %v`,
		metrics.SessionID,
		metrics.TotalTurns,
		metrics.ToolCalls,
		metrics.ToolCallsSuccess,
		metrics.APICalls,
		metrics.TokensUsed,
		metrics.EndTime.Sub(metrics.StartTime).Round(time.Second))
}

// handleSessionsCommand lists saved sessions
func (m *Model) handleSessionsCommand() (tea.Model, tea.Cmd) {
	ctx := context.Background()
	configDir, err := config.GetConfigDir()
	if err != nil {
		m.response = fmt.Sprintf("Error getting config directory: %v", err)
		return m, nil
	}

	sessionMgr, err := session.NewManager(configDir)
	if err != nil {
		m.response = fmt.Sprintf("Error initializing session manager: %v", err)
		return m, nil
	}

	sessions, err := sessionMgr.GetRecentSessions(ctx, 10)
	if err != nil {
		m.response = fmt.Sprintf("Error listing sessions: %v", err)
		return m, nil
	}

	if len(sessions) == 0 {
		m.response = "No saved sessions found."
		return m, nil
	}

	var sb strings.Builder
	sb.WriteString("## Saved Sessions\n\n")
	for i, s := range sessions {
		if i >= 10 {
			sb.WriteString("\n... and more sessions\n")
			break
		}
		sb.WriteString(fmt.Sprintf("%d. **%s** - %s\n", i+1, s.ID[:8], s.CreatedAt.Format("2006-01-02 15:04")))
		sb.WriteString(fmt.Sprintf("   Workspace: %s | Model: %s\n",
			filepath.Base(s.Workspace), s.Model))
		if len(s.Tags) > 0 {
			sb.WriteString(fmt.Sprintf("   Tags: %s\n", strings.Join(s.Tags, ", ")))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("\n**Tip:** Use `/export <session-id>` to export a session to markdown.")

	m.response = sb.String()
	m.messages = append(m.messages, Message{
		Role:      "assistant",
		Content:   m.response,
		Timestamp: time.Now(),
	})
	return m, nil
}

// handleExportCommand exports the current session
func (m *Model) handleExportCommand() (tea.Model, tea.Cmd) {
	if m.sessionTracker == nil {
		m.response = "No active session to export."
		return m, nil
	}

	ctx := context.Background()
	configDir, err := config.GetConfigDir()
	if err != nil {
		m.response = fmt.Sprintf("Error getting config directory: %v", err)
		return m, nil
	}

	sessionMgr, err := session.NewManager(configDir)
	if err != nil {
		m.response = fmt.Sprintf("Error initializing session manager: %v", err)
		return m, nil
	}

	sessionID := m.sessionTracker.GetMetrics().SessionID

	// Export to markdown
	outputPath := filepath.Join(m.workspace, fmt.Sprintf("aztec-session-%s.md", sessionID[:8]))
	if err := sessionMgr.ExportToMarkdown(ctx, sessionID, outputPath); err != nil {
		m.response = fmt.Sprintf("Error exporting session: %v", err)
		return m, nil
	}

	m.response = fmt.Sprintf("✅ Session exported to: %s", outputPath)
	m.messages = append(m.messages, Message{
		Role:      "assistant",
		Content:   m.response,
		Timestamp: time.Now(),
	})
	return m, nil
}

func (m *Model) processWithEngine(content string) tea.Cmd {
	return func() tea.Msg {
		if m.sessionTracker == nil {
			return engineResponseMsg{err: fmt.Errorf("engine not initialized")}
		}

		// Create streaming callback
		streamCallback := func(chunk string) {
			// Send chunk to TUI for display
			m.streamingResponse.WriteString(chunk)
		}

		// Process with engine using streaming
		result, err := m.sessionTracker.ProcessUserInputStream(m.engineCtx, content, streamCallback)
		if err != nil {
			return engineResponseMsg{err: err, content: ""}
		}

		m.isThinking = false
		m.agentState = StateComplete

		return engineResponseMsg{content: result, err: nil}
	}
}

// View renders the UI
func (m *Model) View() string {
	var b strings.Builder

	// Header
	b.WriteString(RenderHeader(m.model, m.provider, m.workspace, m.width))
	b.WriteString("\n")
	b.WriteString(RenderSeparator(m.width))
	b.WriteString("\n")

	// Calculate available space for messages
	// Reserve space for: header (~4 lines), separator (1), input box (~5), footer (~2), spacing (~2)
	reservedSpace := 14
	availableHeight := m.height - reservedSpace
	if availableHeight < 3 {
		availableHeight = 3
	}

	// Calculate how many lines messages will take (accounting for wrapping)
	// and find the right viewport start
	wrapWidth := m.width - 6
	if wrapWidth < 10 {
		wrapWidth = 10
	}

	// Build message lines to calculate total height needed
	type messageLine struct {
		role    string
		content string
	}
	var allLines []messageLine

	for _, msg := range m.messages {
		// Wrap message content
		wrappedLines := wrapTextToLines(msg.Content, wrapWidth)
		for _, line := range wrappedLines {
			allLines = append(allLines, messageLine{role: msg.Role, content: line})
		}
	}

	// Add loading indicator lines if thinking
	loadingLines := 0
	if m.isThinking && m.loadingState != nil {
		loadingLines = 2 // Loading indicator takes ~2 lines
	}

	// Add streaming response lines
	streamingLines := 0
	if m.streamingResponse.Len() > 0 && m.isThinking {
		wrappedStreaming := wrapTextToLines(m.streamingResponse.String(), wrapWidth)
		streamingLines = len(wrappedStreaming) + 1
	}

	totalContentLines := len(allLines) + loadingLines + streamingLines

	// Calculate viewport start - show the most recent content that fits
	viewportStart := 0
	if totalContentLines > availableHeight {
		viewportStart = totalContentLines - availableHeight
	}

	// Render visible message lines
	linesRendered := 0
	for i := viewportStart; i < len(allLines); i++ {
		line := allLines[i]
		if linesRendered >= availableHeight {
			break
		}
		
		// Handle different message roles
		switch line.role {
		case "user":
			b.WriteString(line.content)
			b.WriteString("\n")
			
		case "tool_call", "tool_thought":
			// Tool boxes are already formatted, just add newline
			b.WriteString(line.content)
			b.WriteString("\n")
			linesRendered += 4 // Tool boxes take ~4-5 lines
			
		case "loading":
			// Show loading indicator
			if m.isThinking && m.loadingState != nil {
				loadingBox := &components.LoadingBox{
					State:   string(m.agentState),
					Elapsed: m.elapsedTime,
					MaxWidth: m.width - 4,
				}
				b.WriteString(loadingBox.Render())
				b.WriteString("\n")
				linesRendered += 4
			}
			
		case "assistant":
			b.WriteString("  ")
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("#90EE90")).
				Render("✦ "))
			b.WriteString(line.content)
			b.WriteString("\n")
			
		default:
			b.WriteString("  ")
			b.WriteString(line.content)
			b.WriteString("\n")
		}
		
		linesRendered++
	}

	// Loading indicator - shown during thinking (only if it fits)
	if m.isThinking && linesRendered < availableHeight {
		if m.loadingState != nil {
			state := string(m.agentState)
			details := ""
			if m.currentTool != nil && m.currentTool.Path != "" {
				details = m.currentTool.Path
			}
			b.WriteString("  ")
			b.WriteString(RenderContextualLoading(state, details, m.elapsedTime, m.loadingState))
			b.WriteString("\n")
			linesRendered++
		}
	}

	// Streaming response text (only if it fits)
	if m.streamingResponse.Len() > 0 && m.isThinking && linesRendered < availableHeight {
		wrappedStreaming := wrapTextToLines(m.streamingResponse.String(), wrapWidth)
		for i := 0; i < len(wrappedStreaming) && linesRendered < availableHeight; i++ {
			b.WriteString("  ")
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("#AAAAAA")).
				Render(wrappedStreaming[i]))
			b.WriteString("\n")
			linesRendered++
		}
		if linesRendered < availableHeight {
			b.WriteString("▋\n")
			linesRendered++
		}
	}

	// Input area - simple box like qwen-code
	b.WriteString("\n")
	
	// Ensure minimum width for rendering
	minWidth := 40
	if m.width < minWidth {
		// Terminal too narrow, show simplified view
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#AAAAAA")).Render("  [Terminal too narrow]"))
		b.WriteString("\n")
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render("┌"))
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#00D9FF")).Render("─ ❯ ─"))
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render(strings.Repeat("─", 10) + "┐"))
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render("│ "))
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Render(m.input + "▋"))
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render(" │"))
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render("└" + strings.Repeat("─", 10) + "┘"))
		b.WriteString("\n")
	} else {
		// Top border
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#555555")).
			Render("┌"))
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00D9FF")).
			Render("─ ❯ ─"))
		borderWidth := m.width - 10
		if borderWidth < 10 {
			borderWidth = 10
		}
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#555555")).
			Render(strings.Repeat("─", borderWidth) + "┐"))
		b.WriteString("\n")
		
		// Input line
		inputStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF"))
		cursorStyle := lipgloss.NewStyle().Background(lipgloss.Color("#666666")).Foreground(lipgloss.Color("#FFFFFF"))
		
		var inputLine strings.Builder
		inputLine.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render("│ "))
		
		// Render input with cursor
		displayStart := 0
		displayWidth := m.width - 8
		if displayWidth < 1 {
			displayWidth = 1
		}
		if m.cursorPos > displayWidth-2 {
			displayStart = m.cursorPos - displayWidth + 2
		}
		if displayStart < 0 {
			displayStart = 0
		}

		visibleInput := m.input
		if displayStart > 0 && len(visibleInput) > displayStart {
			visibleInput = visibleInput[displayStart:]
		}
		if len(visibleInput) > displayWidth {
			visibleInput = visibleInput[:displayWidth]
		}

		cursorDisplayPos := m.cursorPos - displayStart
		if cursorDisplayPos < 0 {
			cursorDisplayPos = 0
		}

		for i, ch := range visibleInput {
			if i == cursorDisplayPos {
				inputLine.WriteString(cursorStyle.Render(string(ch)))
			} else {
				inputLine.WriteString(inputStyle.Render(string(ch)))
			}
		}

		// Show cursor at end if at end
		if cursorDisplayPos >= len(visibleInput) {
			inputLine.WriteString(cursorStyle.Render(" "))
		}

		// Pad to fill
		remainingInputWidth := m.width - inputLine.Len() - 4
		if remainingInputWidth > 0 {
			inputLine.WriteString(strings.Repeat(" ", remainingInputWidth))
		}

		inputLine.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#555555")).Render(" │"))
		b.WriteString(inputLine.String())
		b.WriteString("\n")
		
		// Bottom border
		b.WriteString(lipgloss.NewStyle().
			Foreground(lipgloss.Color("#555555")).
			Render("└" + strings.Repeat("─", m.width-4) + "┘"))
		b.WriteString("\n")
	}

	// Suggestions
	if m.showSuggestions && len(m.suggestions) > 0 {
		b.WriteString("\n")
		b.WriteString(renderSuggestions(m.suggestions, m.selectedSuggestion))
	}

	// Footer
	b.WriteString("\n")
	b.WriteString(RenderSeparator(m.width))
	b.WriteString("\n")
	b.WriteString(RenderFooter(m.showShortcuts))

	return b.String()
}

func renderSuggestions(suggestions []filesearch.SearchResult, selected int) string {
	var b strings.Builder
	maxShow := 8
	start := 0
	if selected >= maxShow {
		start = selected - maxShow + 1
	}
	end := start + maxShow
	if end > len(suggestions) {
		end = len(suggestions)
	}

	for i := start; i < end; i++ {
		sug := suggestions[i]
		icon := "  "
		if sug.IsDirectory {
			icon = "📁 "
		} else {
			icon = "📄 "
		}
		if i == selected {
			icon = "▶ "
		}
		
		// Show path
		b.WriteString(fmt.Sprintf("%s%s", icon, sug.Path))
		
		// Show preview for files
		if !sug.IsDirectory && sug.Preview != "" {
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("#666666")).
				Render(fmt.Sprintf(" - %s", sug.Preview)))
		}
		
		// Show size for files
		if !sug.IsDirectory && sug.Size > 0 {
			b.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color("#888888")).
				Render(fmt.Sprintf(" (%.1f KB)", float64(sug.Size)/1024)))
		}
		
		b.WriteString("\n")
	}

	if len(suggestions) > maxShow {
		b.WriteString(fmt.Sprintf("\n  %d/%d", selected+1, len(suggestions)))
	}
	return b.String()
}

// wrapTextToLines wraps text to specified width and returns individual lines
func wrapTextToLines(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}

	var lines []string
	remaining := text

	for len(remaining) > 0 {
		if len(remaining) <= width {
			lines = append(lines, remaining)
			break
		}

		// Try to break at word boundary
		breakPoint := width
		for j := width; j > 0; j-- {
			if remaining[j] == ' ' {
				breakPoint = j
				break
			}
		}

		lines = append(lines, remaining[:breakPoint])
		remaining = remaining[breakPoint:]
		if len(remaining) > 0 && remaining[0] == ' ' {
			remaining = remaining[1:]
		}
	}

	return lines
}

// wrapText wraps text to specified width with proper word breaking
func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	var b strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			b.WriteString("\n  ")
		}

		// Handle lines longer than width by breaking them
		for len(line) > width {
			// Try to break at word boundary
			breakPoint := width
			for j := width; j > 0; j-- {
				if line[j] == ' ' {
					breakPoint = j
					break
				}
			}
			b.WriteString(line[:breakPoint])
			b.WriteString("\n  ")
			line = line[breakPoint:]
			if line != "" && line[0] == ' ' {
				line = line[1:]
			}
		}
		b.WriteString(line)
	}

	return b.String()
}

// Shutdown cleans up resources and shows summary
func (m *Model) Shutdown() {
	if m.engineCancel != nil {
		m.engineCancel()
	}
	if m.ptySession != nil {
		m.ptySession.Close()
	}
	if m.sessionTracker != nil {
		m.sessionTracker.Stop()
		m.sessionTracker.PrintSummary()
	}
}
