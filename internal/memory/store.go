// Package memory provides cross-session memory and learning capabilities.
package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// MemoryType represents the type of memory
type MemoryType string

const (
	MemoryEpisodic  MemoryType = "episodic"  // Past sessions
	MemorySemantic  MemoryType = "semantic"  // Learned facts
	MemoryProcedural MemoryType = "procedural" // Successful patterns
)

// MemoryRecord represents a memory entry
type MemoryRecord struct {
	ID        string            `json:"id"`
	Type      MemoryType        `json:"type"`
	Content   string            `json:"content"`
	Metadata  MemoryMetadata    `json:"metadata"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Tags      []string          `json:"tags"`
}

// MemoryMetadata contains memory metadata
type MemoryMetadata struct {
	Project     string   `json:"project,omitempty"`
	SessionID   string   `json:"session_id,omitempty"`
	Outcome     string   `json:"outcome,omitempty"`
	ToolsUsed   []string `json:"tools_used,omitempty"`
	Success     bool     `json:"success,omitempty"`
	Duration    int64    `json:"duration_ms,omitempty"`
}

// SessionRecord represents a recorded session
type SessionRecord struct {
	ID           string             `json:"id"`
	ParentID     string             `json:"parent_id,omitempty"`
	Workspace    string             `json:"workspace"`
	Model        string             `json:"model"`
	Provider     string             `json:"provider"`
	SystemPrompt string             `json:"system_prompt"`
	StartTime    time.Time          `json:"start_time"`
	EndTime      time.Time          `json:"end_time"`
	Turns        int                `json:"turns"`
	ToolCalls    int                `json:"tool_calls"`
	TokensUsed   int                `json:"tokens_used"`
	Outcome      string             `json:"outcome,omitempty"`
	Tags         []string           `json:"tags"`
	Metadata     map[string]any     `json:"metadata,omitempty"`
}

// Store defines the interface for memory storage
type Store interface {
	// Memory CRUD
	StoreMemory(ctx context.Context, record *MemoryRecord) error
	GetMemory(ctx context.Context, id string) (*MemoryRecord, error)
	DeleteMemory(ctx context.Context, id string) error
	SearchMemories(ctx context.Context, query string, filters SearchFilters) ([]MemoryRecord, error)

	// Session management
	StoreSession(ctx context.Context, session *SessionRecord) error
	GetSession(ctx context.Context, id string) (*SessionRecord, error)
	ListSessions(ctx context.Context, filters SessionFilters) ([]SessionSummary, error)
	DeleteSession(ctx context.Context, id string) error

	// Pattern management
	GetPatterns(ctx context.Context, workspace string) ([]*LearnedPattern, error)
	SavePattern(ctx context.Context, pattern *LearnedPattern) error

	// Knowledge management
	GetKnowledge(ctx context.Context, projectPath string) (*ProjectKnowledge, error)
	SaveKnowledge(ctx context.Context, knowledge *ProjectKnowledge) error

	// Close
	Close() error
}

// SearchFilters filters memory search
type SearchFilters struct {
	Type      MemoryType
	Project   string
	SessionID string
	Tags      []string
	Limit     int
	Offset    int
}

// SessionFilters filters session listing
type SessionFilters struct {
	Workspace string
	Provider  string
	Model     string
	Tags      []string
	Limit     int
	Offset    int
}

// SessionSummary is a lightweight session summary
type SessionSummary struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Model     string    `json:"model"`
	StartTime time.Time `json:"start_time"`
	Turns     int       `json:"turns"`
	Outcome   string    `json:"outcome"`
	Tags      []string  `json:"tags"`
}

// SQLiteStore implements Store using SQLite
type SQLiteStore struct {
	mu   sync.RWMutex
	db   *sql.DB
	path string
}

// NewSQLiteStore creates a new SQLite store
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	store := &SQLiteStore{
		db:   db,
		path: dbPath,
	}

	if err := store.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return store, nil
}

// initSchema creates the database schema
func (s *SQLiteStore) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS memories (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		content TEXT NOT NULL,
		metadata JSON,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		tags JSON
	);

	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		parent_id TEXT,
		workspace TEXT NOT NULL,
		model TEXT NOT NULL,
		provider TEXT NOT NULL,
		system_prompt TEXT,
		start_time DATETIME NOT NULL,
		end_time DATETIME,
		turns INTEGER DEFAULT 0,
		tool_calls INTEGER DEFAULT 0,
		tokens_used INTEGER DEFAULT 0,
		outcome TEXT,
		tags JSON,
		metadata JSON
	);

	CREATE TABLE IF NOT EXISTS conversation_turns (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		timestamp DATETIME NOT NULL,
		user_message TEXT NOT NULL,
		agent_response JSON,
		tool_result JSON,
		tokens INTEGER DEFAULT 0,
		is_plain_text BOOLEAN DEFAULT FALSE,
		FOREIGN KEY (session_id) REFERENCES sessions(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS patterns (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT,
		workspace TEXT,
		context TEXT,
		steps JSON,
		success_count INTEGER DEFAULT 1,
		last_used DATETIME DEFAULT CURRENT_TIMESTAMP,
		tags JSON
	);

	CREATE TABLE IF NOT EXISTS facts (
		id TEXT PRIMARY KEY,
		project_path TEXT NOT NULL,
		content TEXT NOT NULL,
		category TEXT,
		confidence REAL DEFAULT 1.0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_memories_type ON memories(type);
	CREATE INDEX IF NOT EXISTS idx_memories_tags ON memories(tags);
	CREATE INDEX IF NOT EXISTS idx_sessions_workspace ON sessions(workspace);
	CREATE INDEX IF NOT EXISTS idx_sessions_start_time ON sessions(start_time);
	CREATE INDEX IF NOT EXISTS idx_conversation_session ON conversation_turns(session_id);
	CREATE INDEX IF NOT EXISTS idx_patterns_workspace ON patterns(workspace);
	CREATE INDEX IF NOT EXISTS idx_facts_project ON facts(project_path);
	`

	_, err := s.db.Exec(schema)
	return err
}

// StoreMemory stores a memory record
func (s *SQLiteStore) StoreMemory(ctx context.Context, record *MemoryRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if record.ID == "" {
		record.ID = generateID()
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now()
	}
	record.UpdatedAt = time.Now()

	metadataJSON, _ := json.Marshal(record.Metadata)
	tagsJSON, _ := json.Marshal(record.Tags)

	query := `
	INSERT OR REPLACE INTO memories (id, type, content, metadata, created_at, updated_at, tags)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.ExecContext(ctx, query,
		record.ID,
		record.Type,
		record.Content,
		string(metadataJSON),
		record.CreatedAt,
		record.UpdatedAt,
		string(tagsJSON),
	)

	return err
}

// GetMemory retrieves a memory record
func (s *SQLiteStore) GetMemory(ctx context.Context, id string) (*MemoryRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `
	SELECT id, type, content, metadata, created_at, updated_at, tags
	FROM memories WHERE id = ?
	`

	row := s.db.QueryRowContext(ctx, query, id)
	return scanMemory(row)
}

// DeleteMemory deletes a memory record
func (s *SQLiteStore) DeleteMemory(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.ExecContext(ctx, "DELETE FROM memories WHERE id = ?", id)
	return err
}

// SearchMemories searches for memory records
func (s *SQLiteStore) SearchMemories(ctx context.Context, query string, filters SearchFilters) ([]MemoryRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sqlQuery := `
	SELECT id, type, content, metadata, created_at, updated_at, tags
	FROM memories WHERE 1=1
	`

	args := []any{}

	if filters.Type != "" {
		sqlQuery += " AND type = ?"
		args = append(args, filters.Type)
	}

	if filters.Project != "" {
		sqlQuery += " AND json_extract(metadata, '$.project') = ?"
		args = append(args, filters.Project)
	}

	if filters.SessionID != "" {
		sqlQuery += " AND json_extract(metadata, '$.session_id') = ?"
		args = append(args, filters.SessionID)
	}

	if query != "" {
		sqlQuery += " AND content LIKE ?"
		args = append(args, "%"+query+"%")
	}

	limit := filters.Limit
	if limit == 0 {
		limit = 50
	}
	sqlQuery += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, limit, filters.Offset)

	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanMemories(rows)
}

// StoreSession stores a session record
func (s *SQLiteStore) StoreSession(ctx context.Context, session *SessionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tagsJSON, _ := json.Marshal(session.Tags)
	metadataJSON, _ := json.Marshal(session.Metadata)

	query := `
	INSERT OR REPLACE INTO sessions 
	(id, parent_id, workspace, model, provider, system_prompt, start_time, end_time, turns, tool_calls, tokens_used, outcome, tags, metadata)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.ExecContext(ctx, query,
		session.ID,
		session.ParentID,
		session.Workspace,
		session.Model,
		session.Provider,
		session.SystemPrompt,
		session.StartTime,
		session.EndTime,
		session.Turns,
		session.ToolCalls,
		session.TokensUsed,
		session.Outcome,
		string(tagsJSON),
		string(metadataJSON),
	)

	return err
}

// GetSession retrieves a session record
func (s *SQLiteStore) GetSession(ctx context.Context, id string) (*SessionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `
	SELECT id, parent_id, workspace, model, provider, system_prompt, start_time, end_time, turns, tool_calls, tokens_used, outcome, tags, metadata
	FROM sessions WHERE id = ?
	`

	row := s.db.QueryRowContext(ctx, query, id)
	return scanSession(row)
}

// ListSessions lists session summaries
func (s *SQLiteStore) ListSessions(ctx context.Context, filters SessionFilters) ([]SessionSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sqlQuery := `
	SELECT id, workspace, model, start_time, turns, outcome, tags
	FROM sessions WHERE 1=1
	`

	args := []any{}

	if filters.Workspace != "" {
		sqlQuery += " AND workspace LIKE ?"
		args = append(args, "%"+filters.Workspace+"%")
	}

	if filters.Provider != "" {
		sqlQuery += " AND provider = ?"
		args = append(args, filters.Provider)
	}

	if filters.Model != "" {
		sqlQuery += " AND model = ?"
		args = append(args, filters.Model)
	}

	limit := filters.Limit
	if limit == 0 {
		limit = 50
	}
	sqlQuery += " ORDER BY start_time DESC LIMIT ? OFFSET ?"
	args = append(args, limit, filters.Offset)

	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []SessionSummary
	for rows.Next() {
		var s SessionSummary
		var tagsJSON string
		err := rows.Scan(&s.ID, &s.Workspace, &s.Model, &s.StartTime, &s.Turns, &s.Outcome, &tagsJSON)
		if err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(tagsJSON), &s.Tags)
		summaries = append(summaries, s)
	}

	return summaries, rows.Err()
}

// DeleteSession deletes a session record
func (s *SQLiteStore) DeleteSession(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	return err
}

// StoreConversationTurn stores a conversation turn
func (s *SQLiteStore) StoreConversationTurn(ctx context.Context, sessionID string, turn ConversationTurn) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	agentRespJSON, _ := json.Marshal(turn.AgentResponse)
	toolResultJSON, _ := json.Marshal(turn.ToolResult)

	query := `
	INSERT INTO conversation_turns (session_id, timestamp, user_message, agent_response, tool_result, tokens, is_plain_text)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	`

	_, err := s.db.ExecContext(ctx, query,
		sessionID,
		turn.Timestamp,
		turn.UserMessage,
		string(agentRespJSON),
		string(toolResultJSON),
		turn.Tokens,
		turn.IsPlainText,
	)

	return err
}

// GetConversationTurns retrieves conversation turns for a session
func (s *SQLiteStore) GetConversationTurns(ctx context.Context, sessionID string) ([]ConversationTurn, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `
	SELECT timestamp, user_message, agent_response, tool_result, tokens, is_plain_text
	FROM conversation_turns WHERE session_id = ?
	ORDER BY timestamp ASC
	`

	rows, err := s.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var turns []ConversationTurn
	for rows.Next() {
		var turn ConversationTurn
		var agentRespJSON, toolResultJSON string
		err := rows.Scan(&turn.Timestamp, &turn.UserMessage, &agentRespJSON, &toolResultJSON, &turn.Tokens, &turn.IsPlainText)
		if err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(agentRespJSON), &turn.AgentResponse)
		json.Unmarshal([]byte(toolResultJSON), &turn.ToolResult)
		turns = append(turns, turn)
	}

	return turns, rows.Err()
}

// Close closes the database connection
func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

// ConversationTurn represents a conversation turn for storage
type ConversationTurn struct {
	Timestamp     time.Time        `json:"timestamp"`
	UserMessage   string           `json:"user_message"`
	AgentResponse *AgentResponse   `json:"agent_response,omitempty"`
	ToolResult    *ToolResult      `json:"tool_result,omitempty"`
	Tokens        int              `json:"tokens"`
	IsPlainText   bool             `json:"is_plain_text"`
}

// AgentResponse is a simplified agent response for storage
type AgentResponse struct {
	Thought   string `json:"thought,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Content   string `json:"content,omitempty"`
	Explanation string `json:"explanation,omitempty"`
}

// ToolResult is a simplified tool result for storage
type ToolResult struct {
	Success bool   `json:"success"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Helper functions

func scanMemory(row *sql.Row) (*MemoryRecord, error) {
	var record MemoryRecord
	var metadataJSON, tagsJSON string

	err := row.Scan(&record.ID, &record.Type, &record.Content, &metadataJSON, &record.CreatedAt, &record.UpdatedAt, &tagsJSON)
	if err != nil {
		return nil, err
	}

	json.Unmarshal([]byte(metadataJSON), &record.Metadata)
	json.Unmarshal([]byte(tagsJSON), &record.Tags)

	return &record, nil
}

func scanMemories(rows *sql.Rows) ([]MemoryRecord, error) {
	var records []MemoryRecord
	for rows.Next() {
		var record MemoryRecord
		var metadataJSON, tagsJSON string

		err := rows.Scan(&record.ID, &record.Type, &record.Content, &metadataJSON, &record.CreatedAt, &record.UpdatedAt, &tagsJSON)
		if err != nil {
			return nil, err
		}

		json.Unmarshal([]byte(metadataJSON), &record.Metadata)
		json.Unmarshal([]byte(tagsJSON), &record.Tags)

		records = append(records, record)
	}

	return records, rows.Err()
}

func scanSession(row *sql.Row) (*SessionRecord, error) {
	var record SessionRecord
	var tagsJSON, metadataJSON string

	err := row.Scan(&record.ID, &record.ParentID, &record.Workspace, &record.Model, &record.Provider, 
		&record.SystemPrompt, &record.StartTime, &record.EndTime, &record.Turns, &record.ToolCalls,
		&record.TokensUsed, &record.Outcome, &tagsJSON, &metadataJSON)
	if err != nil {
		return nil, err
	}

	json.Unmarshal([]byte(tagsJSON), &record.Tags)
	json.Unmarshal([]byte(metadataJSON), &record.Metadata)

	return &record, nil
}

func generateID() string {
	return fmt.Sprintf("mem_%d", time.Now().UnixNano())
}

// GetSessionTags returns all unique tags from sessions
func (s *SQLiteStore) GetSessionTags(ctx context.Context) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `SELECT DISTINCT tags FROM sessions WHERE tags IS NOT NULL`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tagSet := make(map[string]bool)
	for rows.Next() {
		var tagsJSON string
		if err := rows.Scan(&tagsJSON); err != nil {
			continue
		}
		var tags []string
		if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil {
			continue
		}
		for _, tag := range tags {
			tagSet[tag] = true
		}
	}

	tags := make([]string, 0, len(tagSet))
	for tag := range tagSet {
		tags = append(tags, tag)
	}

	return tags, nil
}

// GetRecentSessions returns the most recent sessions
func (s *SQLiteStore) GetRecentSessions(ctx context.Context, limit int) ([]SessionSummary, error) {
	return s.ListSessions(ctx, SessionFilters{Limit: limit})
}

// SearchSessions searches sessions by workspace or tags
func (s *SQLiteStore) SearchSessions(ctx context.Context, query string, filters SessionFilters) ([]SessionSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	sqlQuery := `
	SELECT id, workspace, model, start_time, turns, outcome, tags
	FROM sessions WHERE 1=1
	`

	args := []any{}

	if query != "" {
		sqlQuery += " AND (workspace LIKE ? OR outcome LIKE ?)"
		args = append(args, "%"+query+"%", "%"+query+"%")
	}

	limit := filters.Limit
	if limit == 0 {
		limit = 50
	}
	sqlQuery += " ORDER BY start_time DESC LIMIT ? OFFSET ?"
	args = append(args, limit, filters.Offset)

	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var summaries []SessionSummary
	for rows.Next() {
		var s SessionSummary
		var tagsJSON string
		err := rows.Scan(&s.ID, &s.Workspace, &s.Model, &s.StartTime, &s.Turns, &s.Outcome, &tagsJSON)
		if err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(tagsJSON), &s.Tags)
		summaries = append(summaries, s)
	}

	return summaries, rows.Err()
}

// GetSessionStats returns session statistics
type SessionStats struct {
	TotalSessions   int     `json:"total_sessions"`
	TotalTurns      int     `json:"total_turns"`
	TotalToolCalls  int     `json:"total_tool_calls"`
	TotalTokens     int     `json:"total_tokens"`
	AvgTurnsPerSession float64 `json:"avg_turns_per_session"`
	AvgToolCallsPerSession float64 `json:"avg_tool_calls_per_session"`
}

// GetStats returns session statistics
func (s *SQLiteStore) GetStats(ctx context.Context) (*SessionStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `
	SELECT 
		COUNT(*) as total_sessions,
		COALESCE(SUM(turns), 0) as total_turns,
		COALESCE(SUM(tool_calls), 0) as total_tool_calls,
		COALESCE(SUM(tokens_used), 0) as total_tokens
	FROM sessions
	`

	var stats SessionStats
	row := s.db.QueryRowContext(ctx, query)
	err := row.Scan(&stats.TotalSessions, &stats.TotalTurns, &stats.TotalToolCalls, &stats.TotalTokens)
	if err != nil {
		return nil, err
	}

	if stats.TotalSessions > 0 {
		stats.AvgTurnsPerSession = float64(stats.TotalTurns) / float64(stats.TotalSessions)
		stats.AvgToolCallsPerSession = float64(stats.TotalToolCalls) / float64(stats.TotalSessions)
	}

	return &stats, nil
}

// CleanupOldSessions deletes sessions older than maxAge
func (s *SQLiteStore) CleanupOldSessions(ctx context.Context, maxAge time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	cutoff := time.Now().Add(-maxAge)
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE start_time < ?", cutoff)
	return err
}

// LearnedPattern represents a learned successful pattern
type LearnedPattern struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Workspace    string    `json:"workspace"`
	Context      string    `json:"context"`
	Steps        []string  `json:"steps"`
	SuccessCount int       `json:"success_count"`
	LastUsed     time.Time `json:"last_used"`
	Tags         []string  `json:"tags"`
}

// ProjectKnowledge represents knowledge about a project
type ProjectKnowledge struct {
	ProjectPath string `json:"project_path"`
	Facts       []Fact `json:"facts"`
}

// Fact represents a fact about a project
type Fact struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Category  string    `json:"category"`
	Confidence float64  `json:"confidence"`
	CreatedAt time.Time `json:"created_at"`
}

// GetPatterns retrieves learned patterns
func (s *SQLiteStore) GetPatterns(ctx context.Context, workspace string) ([]*LearnedPattern, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `SELECT id, name, description, workspace, context, steps, success_count, last_used, tags 
			  FROM patterns WHERE 1=1`
	args := []any{}

	if workspace != "" {
		query += " AND workspace = ?"
		args = append(args, workspace)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var patterns []*LearnedPattern
	for rows.Next() {
		var p LearnedPattern
		var stepsJSON, tagsJSON string
		err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Workspace, &p.Context, 
			&stepsJSON, &p.SuccessCount, &p.LastUsed, &tagsJSON)
		if err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(stepsJSON), &p.Steps)
		json.Unmarshal([]byte(tagsJSON), &p.Tags)
		patterns = append(patterns, &p)
	}

	return patterns, rows.Err()
}

// SavePattern saves a learned pattern
func (s *SQLiteStore) SavePattern(ctx context.Context, pattern *LearnedPattern) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pattern.ID == "" {
		pattern.ID = fmt.Sprintf("pattern_%d", time.Now().UnixNano())
	}

	stepsJSON, _ := json.Marshal(pattern.Steps)
	tagsJSON, _ := json.Marshal(pattern.Tags)

	query := `INSERT OR REPLACE INTO patterns 
			  (id, name, description, workspace, context, steps, success_count, last_used, tags)
			  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := s.db.ExecContext(ctx, query,
		pattern.ID, pattern.Name, pattern.Description, pattern.Workspace, pattern.Context,
		string(stepsJSON), pattern.SuccessCount, pattern.LastUsed, string(tagsJSON))

	return err
}

// GetKnowledge retrieves project knowledge
func (s *SQLiteStore) GetKnowledge(ctx context.Context, projectPath string) (*ProjectKnowledge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `SELECT id, content, category, confidence, created_at FROM facts WHERE project_path = ?`
	rows, err := s.db.QueryContext(ctx, query, projectPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	knowledge := &ProjectKnowledge{ProjectPath: projectPath}
	for rows.Next() {
		var fact Fact
		err := rows.Scan(&fact.ID, &fact.Content, &fact.Category, &fact.Confidence, &fact.CreatedAt)
		if err != nil {
			return nil, err
		}
		knowledge.Facts = append(knowledge.Facts, fact)
	}

	return knowledge, rows.Err()
}

// SaveKnowledge saves project knowledge
func (s *SQLiteStore) SaveKnowledge(ctx context.Context, knowledge *ProjectKnowledge) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Clear existing facts for this project
	_, err = tx.ExecContext(ctx, "DELETE FROM facts WHERE project_path = ?", knowledge.ProjectPath)
	if err != nil {
		return err
	}

	// Insert new facts
	for _, fact := range knowledge.Facts {
		_, err := tx.ExecContext(ctx, 
			`INSERT INTO facts (id, project_path, content, category, confidence, created_at) 
			 VALUES (?, ?, ?, ?, ?, ?)`,
			fact.ID, knowledge.ProjectPath, fact.Content, fact.Category, fact.Confidence, fact.CreatedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
