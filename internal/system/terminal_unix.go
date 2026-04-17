//go:build !windows
// +build !windows

package system

import (
	"io"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"

	"github.com/creack/pty"
)

// PTYSession represents a persistent terminal session
type PTYSession struct {
	pty     *os.File
	cmd     *exec.Cmd
	mu      sync.Mutex
	running bool
}

// TerminalResult holds the output and metadata from a command execution
type TerminalResult struct {
	Output   string
	ExitCode int
	Duration time.Duration
}

// NewPTYSession creates a new persistent shell session
func NewPTYSession() (*PTYSession, error) {
	shell := "bash"
	shellArg := "-l"

	cmd := exec.Command(shell, shellArg)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}

	session := &PTYSession{
		pty:     ptmx,
		cmd:     cmd,
		running: true,
	}

	session.resize(80, 24)

	return session, nil
}

func (p *PTYSession) resize(cols, rows int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return pty.Setsize(p.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

func (p *PTYSession) Execute(command string, timeout time.Duration) (*TerminalResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return nil, ErrSessionClosed
	}

	startTime := time.Now()

	if _, err := p.pty.WriteString(command + "\n"); err != nil {
		return nil, err
	}

	output, err := p.readWithTimeout(timeout)
	if err != nil {
		return nil, err
	}

	cleanOutput := StripANSI(output)

	return &TerminalResult{
		Output:   cleanOutput,
		ExitCode: 0,
		Duration: time.Since(startTime),
	}, nil
}

func (p *PTYSession) readWithTimeout(timeout time.Duration) (string, error) {
	var output string
	deadline := time.Now().Add(timeout)

	buf := make([]byte, 4096)

	for time.Now().Before(deadline) {
		p.pty.SetReadDeadline(deadline)
		n, err := p.pty.Read(buf)
		if err != nil {
			if n > 0 {
				output += string(buf[:n])
			}
			break
		}
		output += string(buf[:n])
		time.Sleep(50 * time.Millisecond)
	}

	return output, nil
}

func (p *PTYSession) Write(data string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, err := p.pty.WriteString(data)
	return err
}

func (p *PTYSession) Read(buf []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pty.Read(buf)
}

func (p *PTYSession) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return nil
	}

	p.running = false
	p.pty.Close()
	return p.cmd.Wait()
}

func (p *PTYSession) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

func (p *PTYSession) GetPTY() *os.File {
	return p.pty
}

func StripANSI(text string) string {
	ansiRegex := regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b[PNX\\^_]`)
	return ansiRegex.ReplaceAllString(text, "")
}

var ErrSessionClosed = io.EOF
