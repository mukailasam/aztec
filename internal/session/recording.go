// Package session provides JSONL-based session recording and resumption.
// Inspired by qwen-code's chat recording service, it enables:
// - Append-only JSONL format for durability
// - Tree structure via parent UUIDs for checkpointing
// - Session listing and resumption
// - Export to markdown/JSON
package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/user/aztec/internal/config"
)

// ChatRecord represents a single record in the session log
type ChatRecord struct {
	UUID       string            `json:"uuid"`
	ParentUUID string            `json:"parent_uuid,omitempty"`
	SessionID  string            `json:"session_id"`
	Timestamp  string            `json:"timestamp"` // ISO 8601
	Type       RecordType        `json:"type"`
	Subtype    string            `json:"subtype,omitempty"`
	CWD        string            `json:"cwd"`
	Message    *MessageContent   `json:"message,omitempty"`
	ToolCall   *ToolCallRecord   `json:"tool_call,omitempty"`
	ToolResult *ToolResultRecord `json:"tool_result,omitempty"`
	Usage      *UsageMetadata    `json:"usage,omitempty"`
	Model      string            `json:"model,omitempty"`
}

// RecordType represents the type of record
type RecordType string

const (
	TypeUser        RecordType = "user"
	TypeAssistant   RecordType = "assistant"
	TypeToolResult  RecordType = "tool_result"
	TypeSystem      RecordType = "system"
	TypeMetadata    RecordType = "metadata"
)

// MessageContent represents a message in Gemini/OpenAI format
type MessageContent struct {
	Parts []Part `json:"parts,omitempty"`
	Role  string `json:"role,omitempty"`
}

// Part represents a part of a message
type Part struct {
	Type       string `json:"type"` // "text", "image", "file"
	Text       string `json:"text,omitempty"`
	InlineData []byte `json:"inline_data,omitempty"`
	FileURI    string `json:"file_uri,omitempty"`
	MIMEType   string `json:"mime_type,omitempty"`
}

// ToolCallRecord represents a tool call
type ToolCallRecord struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Params   map[string]interface{} `json:"params"`
	Status   string                 `json:"status"` // "pending", "success", "error"
}

// ToolResultRecord represents a tool result
type ToolResultRecord struct {
	ToolCallID string `json:"tool_call_id"`
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
}

// UsageMetadata represents token usage
type UsageMetadata struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// RecordingService handles session recording
type RecordingService struct {
	mu            sync.Mutex
	sessionDir    string
	currentFile   *os.File
	writer        *bufio.Writer
	sessionID     string
	lastUUID      string
	recordCount   int
}

// NewRecordingService creates a new recording service
func NewRecordingService() (*RecordingService, error) {
	configDir, err := config.GetConfigDir()
	if err != nil {
		return nil, err
	}

	sessionsDir := filepath.Join(configDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		return nil, err
	}

	return &RecordingService{
		sessionDir: sessionsDir,
	}, nil
}

// StartSession starts a new session recording
func (s *RecordingService) StartSession(workspace, model, provider string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close existing session
	if s.currentFile != nil {
		s.currentFile.Close()
	}

	// Generate new session ID
	s.sessionID = fmt.Sprintf("sess_%s", uuid.New().String()[:8])
	sessionFile := filepath.Join(s.sessionDir, fmt.Sprintf("%s.jsonl", s.sessionID))

	// Create session file
	file, err := os.Create(sessionFile)
	if err != nil {
		return "", err
	}

	s.currentFile = file
	s.writer = bufio.NewWriter(file)
	s.recordCount = 0

	// Write session metadata record
	metadata := ChatRecord{
		UUID:      uuid.New().String(),
		SessionID: s.sessionID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Type:      TypeMetadata,
		CWD:       workspace,
		Message: &MessageContent{
			Parts: []Part{
				{
					Type: "text",
					Text: fmt.Sprintf("Session started with model %s (%s)", model, provider),
				},
			},
		},
	}

	if err := s.appendRecord(metadata); err != nil {
		return "", err
	}

	return s.sessionID, nil
}

// RecordUserMessage records a user message
func (s *RecordingService) RecordUserMessage(text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := ChatRecord{
		UUID:       uuid.New().String(),
		ParentUUID: s.lastUUID,
		SessionID:  s.sessionID,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Type:       TypeUser,
		CWD:        "",
		Message: &MessageContent{
			Parts: []Part{
				{Type: "text", Text: text},
			},
		},
	}

	if err := s.appendRecord(record); err != nil {
		return "", err
	}

	return record.UUID, nil
}

// RecordAssistantResponse records an assistant response
func (s *RecordingService) RecordAssistantResponse(text, model string, usage *UsageMetadata) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := ChatRecord{
		UUID:       uuid.New().String(),
		ParentUUID: s.lastUUID,
		SessionID:  s.sessionID,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Type:       TypeAssistant,
		CWD:        "",
		Message: &MessageContent{
			Parts: []Part{
				{Type: "text", Text: text},
			},
			Role: "assistant",
		},
		Model: model,
		Usage: usage,
	}

	if err := s.appendRecord(record); err != nil {
		return "", err
	}

	return record.UUID, nil
}

// RecordToolCall records a tool call request
func (s *RecordingService) RecordToolCall(id, name string, params map[string]interface{}) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := ChatRecord{
		UUID:       uuid.New().String(),
		ParentUUID: s.lastUUID,
		SessionID:  s.sessionID,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Type:       TypeAssistant,
		Subtype:    "tool_call",
		CWD:        "",
		ToolCall: &ToolCallRecord{
			ID:     id,
			Name:   name,
			Params: params,
			Status: "pending",
		},
	}

	if err := s.appendRecord(record); err != nil {
		return "", err
	}

	return record.UUID, nil
}

// RecordToolResult records a tool result
func (s *RecordingService) RecordToolResult(toolCallID, output, errorMsg string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := ChatRecord{
		UUID:       uuid.New().String(),
		ParentUUID: s.lastUUID,
		SessionID:  s.sessionID,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Type:       TypeToolResult,
		CWD:        "",
		ToolResult: &ToolResultRecord{
			ToolCallID: toolCallID,
			Output:     output,
			Error:      errorMsg,
		},
	}

	if err := s.appendRecord(record); err != nil {
		return "", err
	}

	return record.UUID, nil
}

// appendRecord appends a record to the JSONL file
func (s *RecordingService) appendRecord(record ChatRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}

	if _, err := s.writer.Write(data); err != nil {
		return err
	}
	if _, err := s.writer.WriteString("\n"); err != nil {
		return err
	}

	s.lastUUID = record.UUID
	s.recordCount++

	// Flush every 10 records for durability
	if s.recordCount%10 == 0 {
		if err := s.writer.Flush(); err != nil {
			return err
		}
	}

	return nil
}

// Flush flushes the writer buffer
func (s *RecordingService) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writer.Flush()
}

// Close closes the session file
func (s *RecordingService) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.writer != nil {
		if err := s.writer.Flush(); err != nil {
			return err
		}
	}
	if s.currentFile != nil {
		return s.currentFile.Close()
	}
	return nil
}

// ListSessions lists all saved sessions
func ListSessions(options *ListOptions) ([]SessionInfo, error) {
	configDir, err := config.GetConfigDir()
	if err != nil {
		return nil, err
	}

	sessionsDir := filepath.Join(configDir, "sessions")
	entries, err := os.ReadDir(sessionsDir)
	if err != nil {
		return nil, err
	}

	var sessions []SessionInfo
	maxFiles := options.MaxResults
	if maxFiles == 0 {
		maxFiles = 100
	}

	filesProcessed := 0
	for _, entry := range entries {
		if filesProcessed >= maxFiles {
			break
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".jsonl" {
			continue
		}

		info, err := loadSessionInfo(filepath.Join(sessionsDir, entry.Name()))
		if err != nil {
			continue // Skip unreadable files
		}

		sessions = append(sessions, *info)
		filesProcessed++
	}

	// Sort by start time (newest first)
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartTime.After(sessions[j].StartTime)
	})

	return sessions, nil
}

// ListOptions configures session listing
type ListOptions struct {
	MaxResults int
	Offset     int
}

// loadSessionInfo loads session metadata from a JSONL file
func loadSessionInfo(path string) (*SessionInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var info SessionInfo
	scanner := bufio.NewScanner(file)
	lineCount := 0
	totalTokens := 0

	for scanner.Scan() {
		var record ChatRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			continue
		}

		if record.Type == TypeMetadata && info.ID == "" {
			info.ID = record.SessionID
			info.Workspace = record.CWD
			if record.Message != nil && len(record.Message.Parts) > 0 {
				info.Summary = record.Message.Parts[0].Text
			}
		}

		if record.Model != "" && info.Model == "" {
			info.Model = record.Model
		}

		if record.Usage != nil {
			totalTokens += record.Usage.TotalTokens
		}

		if record.Type == TypeUser {
			lineCount++
		}
	}

	info.TurnCount = lineCount
	info.TokenCount = totalTokens

	// Get file timestamps
	fileInfo, err := os.Stat(path)
	if err == nil {
		info.StartTime = fileInfo.ModTime()
		info.EndTime = fileInfo.ModTime()
	}

	return &info, nil
}

// LoadSessionRecords loads all records for a session
func LoadSessionRecords(sessionID string) ([]ChatRecord, error) {
	configDir, err := config.GetConfigDir()
	if err != nil {
		return nil, err
	}

	sessionFile := filepath.Join(configDir, "sessions", fmt.Sprintf("%s.jsonl", sessionID))
	file, err := os.Open(sessionFile)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var records []ChatRecord
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		var record ChatRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			continue
		}
		records = append(records, record)
	}

	return records, scanner.Err()
}

// ResumeSession loads a session for resumption
func ResumeSession(sessionID string) (*SessionInfo, []ChatRecord, error) {
	records, err := LoadSessionRecords(sessionID)
	if err != nil {
		return nil, nil, err
	}

	configDir, err := config.GetConfigDir()
	if err != nil {
		return nil, nil, err
	}

	sessionFile := filepath.Join(configDir, "sessions", fmt.Sprintf("%s.jsonl", sessionID))
	info, err := loadSessionInfo(sessionFile)
	if err != nil {
		return nil, nil, err
	}

	return info, records, nil
}
