// Package engine provides the core agentic runtime.
package engine

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/user/aztec/internal/tools"
)

// ToolCallParser parses LLM responses to extract tool calls
// Inspired by Claude Code's query.ts tool call extraction
type ToolCallParser struct {
	// Patterns for extracting tool calls from various formats
	jsonBlockPattern    *regexp.Regexp
	thoughtBlockPattern *regexp.Regexp
	toolCallPattern     *regexp.Regexp
}

// ParsedToolCall represents an extracted tool call
type ParsedToolCall struct {
	Thought     string
	Tool        tools.ToolType
	Command     string
	Path        string
	Content     string
	OldString   string
	NewString   string
	Pattern     string
	Query       string
	Todos       []tools.Todo
	Explanation string
	IsPlainText bool // True if no tool call found
}

// NewToolCallParser creates a new parser
func NewToolCallParser() *ToolCallParser {
	return &ToolCallParser{
		// Match JSON blocks: { ... } (without backticks)
		jsonBlockPattern: regexp.MustCompile(`(?s)({\s*"[^"]+"\s*:[\s\S]*?})`),
		// Match thought blocks: <thought>...</thought>
		thoughtBlockPattern: regexp.MustCompile(`(?s)<thought>(.*?)</thought>`),
		// Match tool call format: {"tool": "TOOL_NAME", ...}
		toolCallPattern: regexp.MustCompile(`(?s){\s*"tool"\s*:\s*"[A-Z_]+"[\s\S]*?}`),
	}
}

// Parse extracts tool calls from LLM response text
// This is the critical function that determines if Aztec ACTS or just CHATS
func (p *ToolCallParser) Parse(content string) *ParsedToolCall {
	content = strings.TrimSpace(content)

	// Strategy 1: Try direct JSON parse first (most reliable)
	if strings.HasPrefix(content, "{") && strings.HasSuffix(content, "}") {
		result := p.parseJSON(content)
		if result != nil {
			return result
		}
	}

	// Strategy 2: Look for JSON code blocks
	matches := p.jsonBlockPattern.FindAllStringSubmatch(content, -1)
	for _, match := range matches {
		if len(match) > 1 {
			result := p.parseJSON(match[1])
			if result != nil {
				return result
			}
		}
	}

	// Strategy 3: Look for tool call pattern in text
	toolMatches := p.toolCallPattern.FindAllString(content, -1)
	for _, toolMatch := range toolMatches {
		result := p.parseJSON(toolMatch)
		if result != nil {
			return result
		}
	}

	// Strategy 4: Extract thought and treat as plain text
	thought := ""
	thoughtMatches := p.thoughtBlockPattern.FindStringSubmatch(content)
	if len(thoughtMatches) > 1 {
		thought = strings.TrimSpace(thoughtMatches[1])
	}

	// No tool call found - return as plain text
	return &ParsedToolCall{
		Thought:     thought,
		IsPlainText: true,
		Explanation: extractExplanation(content),
	}
}

// parseJSON attempts to parse JSON into a tool call
func (p *ToolCallParser) parseJSON(jsonStr string) *ParsedToolCall {
	// First try: parse as full AgentResponse
	var response AgentResponse
	if err := json.Unmarshal([]byte(jsonStr), &response); err == nil {
		// Validate: must have a real tool type
		if isValidToolType(response.Tool) {
			return &ParsedToolCall{
				Thought:     response.Thought,
				Tool:        response.Tool,
				Command:     response.Command,
				Path:        response.Path,
				Content:     response.Content,
				OldString:   response.OldString,
				NewString:   response.NewString,
				Pattern:     response.Pattern,
				Query:       response.Query,
				Todos:       response.Todos,
				Explanation: response.Explanation,
				IsPlainText: false,
			}
		}
		// Has JSON but no valid tool - might be chat response in JSON clothing
		if response.Tool == "" || response.Tool == "NONE" || response.Tool == "CHAT" {
			return nil // Fall through to plain text
		}
	}

	// Second try: parse as minimal tool call format
	var minimal struct {
		Tool     string         `json:"tool"`
		Command  string         `json:"command"`
		Path     string         `json:"path"`
		Content  string         `json:"content"`
		Todos    []tools.Todo   `json:"todos"`
		Thought  string         `json:"thought"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &minimal); err == nil {
		if isValidToolType(tools.ToolType(minimal.Tool)) {
			return &ParsedToolCall{
				Thought:     minimal.Thought,
				Tool:        tools.ToolType(minimal.Tool),
				Command:     minimal.Command,
				Path:        minimal.Path,
				Content:     minimal.Content,
				Todos:       minimal.Todos,
				IsPlainText: false,
			}
		}
	}

	return nil
}

// isValidToolType checks if a tool type is valid
func isValidToolType(tool tools.ToolType) bool {
	validTools := map[tools.ToolType]bool{
		tools.ToolTypeTerminal:   true,
		tools.ToolTypeReadFile:   true,
		tools.ToolTypeWriteFile:  true,
		tools.ToolTypeEdit:       true,
		tools.ToolTypeListFiles:  true,
		tools.ToolTypeGlob:       true,
		tools.ToolTypeGrep:       true,
		tools.ToolTypeTodoWrite:  true,
		tools.ToolTypeDone:       true,
		tools.ToolTypeGitDiff:    true,
		tools.ToolTypeGitStatus:  true,
		tools.ToolTypeGitCommit:  true,
		tools.ToolTypeGitBranch:  true,
	}
	return validTools[tool]
}

// extractExplanation tries to find explanation text from response
func extractExplanation(content string) string {
	// Remove JSON blocks (simple approach - just find { } blocks)
	content = regexp.MustCompile(`(?s){\s*"[^"]+"\s*:[\s\S]*?}`).ReplaceAllString(content, "")
	// Remove thought blocks
	content = regexp.MustCompile(`(?s)<thought>.*?</thought>`).ReplaceAllString(content, "")
	// Look for explanation markers
	markers := []string{"Explanation:", "Summary:", "Done:", "Complete:"}
	for _, marker := range markers {
		idx := strings.Index(content, marker)
		if idx != -1 {
			return strings.TrimSpace(content[idx+len(marker):])
		}
	}
	return strings.TrimSpace(content)
}

// CleanResponse removes tool call formatting from text responses
func CleanResponse(content string) string {
	// Remove JSON blocks
	content = regexp.MustCompile(`(?s){\s*"[^"]+"\s*:[\s\S]*?}`).ReplaceAllString(content, "")
	// Remove thought blocks
	content = regexp.MustCompile(`(?s)<thought>.*?</thought>`).ReplaceAllString(content, "")
	// Clean up whitespace
	return strings.TrimSpace(content)
}
