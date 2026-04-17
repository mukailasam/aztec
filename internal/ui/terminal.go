package ui

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Colors defines ANSI color codes
type Colors struct {
	Reset   string
	Bold    string
	Dim     string
	Underline string

	// Foreground colors
	Black   string
	Red     string
	Green   string
	Yellow  string
	Blue    string
	Magenta string
	Cyan    string
	White   string

	// Bright foreground colors
	BrightBlack   string
	BrightRed     string
	BrightGreen   string
	BrightYellow  string
	BrightBlue    string
	BrightMagenta string
	BrightCyan    string
	BrightWhite   string

	// Background colors
	BgBlack   string
	BgRed     string
	BgGreen   string
	BgYellow  string
	BgBlue    string
	BgMagenta string
	BgCyan    string
	BgWhite   string
}

// NoColors returns a colors struct with all codes empty
func NoColors() *Colors {
	return &Colors{
		Reset: "", Bold: "", Dim: "", Underline: "",
		Black: "", Red: "", Green: "", Yellow: "", Blue: "", Magenta: "", Cyan: "", White: "",
		BrightBlack: "", BrightRed: "", BrightGreen: "", BrightYellow: "",
		BrightBlue: "", BrightMagenta: "", BrightCyan: "", BrightWhite: "",
		BgBlack: "", BgRed: "", BgGreen: "", BgYellow: "",
		BgBlue: "", BgMagenta: "", BgCyan: "", BgWhite: "",
	}
}

// DefaultColors returns a colors struct with ANSI codes
func DefaultColors() *Colors {
	return &Colors{
		Reset:   "\033[0m",
		Bold:    "\033[1m",
		Dim:     "\033[2m",
		Underline: "\033[4m",

		Black:   "\033[30m",
		Red:     "\033[31m",
		Green:   "\033[32m",
		Yellow:  "\033[33m",
		Blue:    "\033[34m",
		Magenta: "\033[35m",
		Cyan:    "\033[36m",
		White:   "\033[37m",

		BrightBlack:   "\033[90m",
		BrightRed:     "\033[91m",
		BrightGreen:   "\033[92m",
		BrightYellow:  "\033[93m",
		BrightBlue:    "\033[94m",
		BrightMagenta: "\033[95m",
		BrightCyan:    "\033[96m",
		BrightWhite:   "\033[97m",

		BgBlack:   "\033[40m",
		BgRed:     "\033[41m",
		BgGreen:   "\033[42m",
		BgYellow:  "\033[43m",
		BgBlue:    "\033[44m",
		BgMagenta: "\033[45m",
		BgCyan:    "\033[46m",
		BgWhite:   "\033[47m",
	}
}

// Terminal provides formatted terminal output
type Terminal struct {
	Colors *Colors
	Verbose bool
}

// NewTerminal creates a new terminal formatter
func NewTerminal(enableColors, verbose bool) *Terminal {
	colors := DefaultColors()
	if !enableColors || os.Getenv("NO_COLOR") != "" {
		colors = NoColors()
	}

	return &Terminal{
		Colors:  colors,
		Verbose: verbose,
	}
}

// PrintSplash displays the startup splash screen
func (t *Terminal) PrintSplash(version, workspace, model, provider string) {
	splashArt := `
▄████▄  ███████ ███████ ███████ ▄████▄
 █▀    ▀  █▄▄▄▄▄▄ █▄▄▄▄▄▄ █▄▄▄▄▄▄ █▀    ▀
 █        █▀▀▀▀▀▀ █▀▀▀▀▀▀ █▀▀▀▀▀▀ █
 █▄    ▄  █▄▄▄▄▄▄ █▄▄▄▄▄▄ █▄▄▄▄▄▄ █▄    ▄
  ▀████▀  ███████ ███████ ███████  ▀████▀
`

	c := t.Colors
	fmt.Println(c.Cyan + splashArt + c.Reset)
	fmt.Printf("  %s>_%s %sAztec Agentic Runtime%s (v%s) | Privacy-First Local AI\n", c.Bold, c.Reset, c.Bold, c.Reset, version)
	fmt.Printf("  Workspace: %s%s%s\n", c.Green, workspace, c.Reset)
	fmt.Printf("  Model: %s%s%s (%s)\n", c.Yellow, model, c.Reset, provider)
	fmt.Println(strings.Repeat("─", 60))
}

// PrintThought displays the agent's reasoning
func (t *Terminal) PrintThought(thought string) {
	c := t.Colors
	if !t.Verbose {
		return
	}
	fmt.Printf("\n%s[Thought]:%s %s%s%s\n", c.Dim, c.Reset, c.Dim, thought, c.Reset)
}

// PrintToolCall displays a tool execution
func (t *Terminal) PrintToolCall(toolType string, details string) {
	c := t.Colors
	fmt.Printf("\n%s[Tool]:%s %s%s%s - %s\n", c.Blue, c.Reset, c.Bold, toolType, c.Reset, details)
}

// PrintToolSuccess displays a successful tool execution
func (t *Terminal) PrintToolSuccess(toolType string, message string) {
	c := t.Colors
	fmt.Printf("%s✓%s %s: %s\n", c.Green, c.Reset, toolType, message)
}

// PrintToolError displays a failed tool execution
func (t *Terminal) PrintToolError(toolType string, err error) {
	c := t.Colors
	fmt.Printf("%s✗%s %s: %s\n", c.Red, c.Reset, toolType, err)
}

// PrintError displays an error message
func (t *Terminal) PrintError(format string, args ...interface{}) {
	c := t.Colors
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s[Error]:%s %s\n", c.Red, c.Reset, msg)
}

// PrintWarning displays a warning message
func (t *Terminal) PrintWarning(format string, args ...interface{}) {
	c := t.Colors
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s[Warning]:%s %s\n", c.Yellow, c.Reset, msg)
}

// PrintInfo displays an info message
func (t *Terminal) PrintInfo(format string, args ...interface{}) {
	c := t.Colors
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s[Info]:%s %s\n", c.Cyan, c.Reset, msg)
}

// PrintSuccess displays a success message
func (t *Terminal) PrintSuccess(format string, args ...interface{}) {
	c := t.Colors
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s[Success]:%s %s\n", c.Green, c.Reset, msg)
}

// PrintDebug displays a debug message (only in verbose mode)
func (t *Terminal) PrintDebug(format string, args ...interface{}) {
	if !t.Verbose {
		return
	}
	c := t.Colors
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("%s[Debug]:%s %s\n", c.Dim, c.Reset, msg)
}

// PrintResponse displays the agent's response
func (t *Terminal) PrintResponse(content string) {
	c := t.Colors
	fmt.Printf("\n%s%s%s\n", c.White, content, c.Reset)
}

// PrintSessionSummary displays the session summary on exit
func (t *Terminal) PrintSessionSummary(sessionID string, duration time.Duration, turns int, apiCalls int, toolCalls int, successCount, failCount, confirmations int) {
	c := t.Colors
	
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Printf("%s  AZTEC SESSION SUMMARY%s\n", c.Bold+c.Cyan, c.Reset)
	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("  Session ID:     %s\n", sessionID[:8])
	fmt.Printf("  Duration:       %s\n", duration.Round(time.Second))
	fmt.Printf("  Total Turns:    %d\n", turns)
	fmt.Printf("  API Calls:      %d\n", apiCalls)
	fmt.Printf("  Tool Calls:     %d\n", toolCalls)
	fmt.Printf("  Confirmations:  %d\n", confirmations)
	
	if failCount > 0 {
		fmt.Printf("\n  Tool Results:   %s%d succeeded%s, %s%d failed%s\n", 
			c.Green, successCount, c.Reset, c.Red, failCount, c.Reset)
	} else {
		fmt.Printf("\n  Tool Results:   %s%d succeeded%s\n", c.Green, successCount, c.Reset)
	}
	fmt.Println(strings.Repeat("=", 60))
}

// FormatCode formats code with syntax highlighting hints
func (t *Terminal) FormatCode(code, language string) string {
	c := t.Colors
	if language == "" {
		language = "text"
	}
	return fmt.Sprintf("%s%s```%s\n%s\n%s```%s", c.Dim, c.Bold, language, code, c.Dim, c.Reset)
}

// Prompt displays a prompt for user input
func (t *Terminal) Prompt() string {
	c := t.Colors
	return fmt.Sprintf("%s>_%s ", c.Bold+c.Green, c.Reset)
}

// Confirm asks for user confirmation
func (t *Terminal) Confirm(action string) bool {
	c := t.Colors
	fmt.Printf("%s[Aztec] Run \"%s\"? (y/n/e): %s", c.Yellow, action, c.Reset)

	var input string
	fmt.Scanln(&input)
	input = strings.ToLower(strings.TrimSpace(input))

	return input == "y" || input == "yes"
}

// ShowHelp displays available commands
func (t *Terminal) ShowHelp() {
	c := t.Colors
	
	helpText := `
%sAvailable Commands:%s
  /quit, /exit, /q     End the session
  /help, /h            Show this help
  /status, /s          Show session statistics
  /clear               Clear conversation history
  /model               Show/change current model
  /config              Show configuration
  /shell               Drop into direct shell mode

%sUsage:%s
  - Type natural language instructions
  - Use @filename to reference files in your prompt
  - Confirm tool actions with y/n/e (yes/no/edit)

%sExamples:%s
  > Fix the bug in @main.go where the counter doesn't reset
  > Add error handling to the database connection
  > Run the tests and fix any failures
`
	
	fmt.Printf(helpText, 
		c.Bold, c.Reset,
		c.Bold, c.Reset,
		c.Bold, c.Reset)
}

// ShowStatus displays current session status
func (t *Terminal) ShowStatus(sessionID string, turns int, memoryUsage string) {
	c := t.Colors
	fmt.Printf("\n%sSession:%s %s | %sTurns:%s %d | %sMemory:%s %s\n",
		c.Cyan, c.Reset,
		sessionID[:8],
		c.Yellow, c.Reset, turns,
		c.Green, c.Reset, memoryUsage)
}

// ClearScreen clears the terminal screen
func (t *Terminal) ClearScreen() {
	// ANSI escape code to clear screen
	fmt.Print("\033[2J\033[H")
}

// Spinner displays a loading spinner
type Spinner struct {
	chars    []string
	index    int
	colors   *Colors
	message  string
	running  bool
	done     chan bool
}

// NewSpinner creates a new spinner
func NewSpinner(colors *Colors, message string) *Spinner {
	return &Spinner{
		chars:   []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
		colors:  colors,
		message: message,
		done:    make(chan bool),
	}
}

// Start begins the spinner animation
func (s *Spinner) Start() {
	s.running = true
	go func() {
		for s.running {
			fmt.Printf("\r%s %s %s", s.colors.Cyan, s.chars[s.index], s.message)
			s.index = (s.index + 1) % len(s.chars)
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Printf("\r\033[K") // Clear line
	}()
}

// Stop stops the spinner animation
func (s *Spinner) Stop() {
	s.running = false
	time.Sleep(120 * time.Millisecond) // Wait for last frame
}

// UpdateMessage updates the spinner message
func (s *Spinner) UpdateMessage(message string) {
	s.message = message
}
