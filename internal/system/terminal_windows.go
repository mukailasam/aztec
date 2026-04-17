//go:build windows
// +build windows

package system

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// PTYSession represents a persistent terminal session on Windows
// Uses exec.Cmd with pipes for PowerShell or CMD
type PTYSession struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	stderr   io.ReadCloser
	mu       sync.Mutex
	running  bool
	scanner  *bufio.Scanner
	outputCh chan string
	errCh    chan error
	shell    string
}

// TerminalResult holds the output and metadata from a command execution
type TerminalResult struct {
	Output   string
	ExitCode int
	Duration time.Duration
}

// NewPTYSession creates a new persistent shell session for Windows
func NewPTYSession() (*PTYSession, error) {
	// Use PowerShell for better compatibility
	shell := "powershell"
	shellArg := "-NoLogo"

	cmd := exec.Command(shell, shellArg)

	// Set up process attributes for Windows
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    false,
		CreationFlags: 0,
	}

	// Create pipes for stdin, stdout, stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	session := &PTYSession{
		cmd:      cmd,
		stdin:    stdin,
		stdout:   stdout,
		stderr:   stderr,
		running:  false,
		outputCh: make(chan string, 100),
		errCh:    make(chan error, 10),
		shell:    shell,
	}

	// Start the process
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start %s: %w", shell, err)
	}

	session.running = true

	// Start goroutines to read output
	go session.readOutput()
	go session.readErrors()

	return session, nil
}

// readOutput continuously reads from stdout
func (p *PTYSession) readOutput() {
	scanner := bufio.NewScanner(p.stdout)
	for scanner.Scan() {
		line := scanner.Text()
		p.mu.Lock()
		if p.running {
			select {
			case p.outputCh <- line:
			default:
				// Channel full, drop the line
			}
		}
		p.mu.Unlock()
	}
}

// readErrors continuously reads from stderr
func (p *PTYSession) readErrors() {
	scanner := bufio.NewScanner(p.stderr)
	for scanner.Scan() {
		line := scanner.Text()
		p.mu.Lock()
		if p.running {
			select {
			case p.errCh <- fmt.Errorf("stderr: %s", line):
			default:
			}
		}
		p.mu.Unlock()
	}
}

// Execute runs a command in the persistent session and returns the output
func (p *PTYSession) Execute(command string, timeout time.Duration) (*TerminalResult, error) {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil, ErrSessionClosed
	}
	p.mu.Unlock()

	startTime := time.Now()

	// Write command with newline
	if _, err := p.stdin.Write([]byte(command + "\n")); err != nil {
		return nil, fmt.Errorf("failed to write command: %w", err)
	}

	// Read output with timeout
	output, err := p.readWithTimeout(timeout)
	if err != nil && err != ErrSessionClosed {
		return nil, err
	}

	// Strip ANSI codes for LLM consumption
	cleanOutput := StripANSI(output)

	return &TerminalResult{
		Output:   cleanOutput,
		ExitCode: 0,
		Duration: time.Since(startTime),
	}, nil
}

// readWithTimeout reads from the output channel until timeout
func (p *PTYSession) readWithTimeout(timeout time.Duration) (string, error) {
	var output strings.Builder
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		select {
		case line := <-p.outputCh:
			output.WriteString(line)
			output.WriteString("\n")
			// Small delay to collect more output
			time.Sleep(100 * time.Millisecond)
		case err := <-p.errCh:
			output.WriteString(err.Error())
			output.WriteString("\n")
		case <-time.After(500 * time.Millisecond):
			// No more output, return what we have
			return output.String(), nil
		}
	}

	return output.String(), nil
}

// Write sends raw input to the session
func (p *PTYSession) Write(data string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.running {
		return ErrSessionClosed
	}
	_, err := p.stdin.Write([]byte(data))
	return err
}

// Read reads available output from the session (non-blocking)
func (p *PTYSession) Read(buf []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return 0, ErrSessionClosed
	}

	select {
	case line := <-p.outputCh:
		n := copy(buf, line)
		return n, nil
	default:
		return 0, nil
	}
}

// Close terminates the session
func (p *PTYSession) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return nil
	}

	p.running = false

	// Close stdin
	if p.stdin != nil {
		p.stdin.Close()
	}

	// Kill the process
	if p.cmd != nil && p.cmd.Process != nil {
		p.cmd.Process.Kill()
	}

	return nil
}

// IsRunning returns whether the session is active
func (p *PTYSession) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// GetPTY returns nil on Windows (no PTY)
func (p *PTYSession) GetPTY() *os.File {
	return nil
}

// StripANSI removes ANSI escape codes from text
func StripANSI(text string) string {
	ansiRegex := regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b[PNX\\^_]`)
	return ansiRegex.ReplaceAllString(text, "")
}

// Custom errors
var ErrSessionClosed = io.EOF
