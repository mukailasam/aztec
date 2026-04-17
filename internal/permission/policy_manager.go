// Package permission provides granular permission management with pattern-based rules.
package permission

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

	"github.com/user/aztec/internal/system"
)

// Decision represents a permission decision
type Decision string

const (
	DecisionAllow Decision = "allow"
	DecisionAsk   Decision = "ask"
	DecisionDeny  Decision = "deny"
)

// Rule represents a permission rule
type Rule struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	ToolPattern    string    `json:"tool_pattern"`     // Glob pattern for tool names
	CommandPattern string    `json:"command_pattern"`  // Regex for shell commands
	PathPattern    string    `json:"path_pattern"`     // Glob for file paths
	Decision       Decision  `json:"decision"`
	Reason         string    `json:"reason"`
	Priority       int       `json:"priority"` // Higher = evaluated first
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Policy represents a complete permission policy
type Policy struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Rules           []Rule   `json:"rules"`
	TrustedDirs     []string `json:"trusted_dirs"`
	DefaultDecision Decision `json:"default_decision"`
	Version         int      `json:"version"`
}

// ToolContext contains context for permission evaluation
type ToolContext struct {
	Workspace  string
	SessionID  string
	ApprovalMode string
}

// Manager manages permission evaluation
type Manager struct {
	mu      sync.RWMutex
	policy  *Policy
	rules   []*compiledRule
}

// compiledRule is a rule with pre-compiled patterns
type compiledRule struct {
	Rule
	toolRegex    *regexp.Regexp
	pathMatcher  func(string) bool
	cmdRegex     *regexp.Regexp
}

// NewManager creates a new permission manager
func NewManager(policy *Policy) (*Manager, error) {
	m := &Manager{
		policy: policy,
	}

	if err := m.compileRules(); err != nil {
		return nil, err
	}

	return m, nil
}

// compileRules compiles all rule patterns for efficient matching
func (m *Manager) compileRules() error {
	m.rules = make([]*compiledRule, 0, len(m.policy.Rules))

	for _, rule := range m.policy.Rules {
		cr := &compiledRule{Rule: rule}

		// Compile tool pattern as regex
		if rule.ToolPattern != "" {
			regex, err := globToRegex(rule.ToolPattern)
			if err != nil {
				return fmt.Errorf("invalid tool pattern '%s': %w", rule.ToolPattern, err)
			}
			cr.toolRegex = regex
		}

		// Compile command pattern as regex
		if rule.CommandPattern != "" {
			regex, err := regexp.Compile("(?i)" + rule.CommandPattern)
			if err != nil {
				return fmt.Errorf("invalid command pattern '%s': %w", rule.CommandPattern, err)
			}
			cr.cmdRegex = regex
		}

		// Compile path pattern as glob matcher
		if rule.PathPattern != "" {
			pattern := rule.PathPattern
			cr.pathMatcher = func(path string) bool {
				matched, _ := filepath.Match(pattern, path)
				return matched
			}
		}

		m.rules = append(m.rules, cr)
	}

	// Sort by priority (highest first)
	sortRulesByPriority(m.rules)

	return nil
}

// Evaluate evaluates permission for a tool invocation
func (m *Manager) Evaluate(ctx context.Context, toolName string, params map[string]any, toolCtx ToolContext) Decision {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Extract path from params if present
	path := extractPath(params)

	// Extract command if this is a TERMINAL tool
	command := ""
	if toolName == "TERMINAL" || toolName == "SHELL" {
		if cmd, ok := params["command"].(string); ok {
			command = cmd
		}
	}

	// Evaluate rules in priority order
	for _, rule := range m.rules {
		if rule.matches(toolName, command, path, toolCtx.Workspace) {
			return rule.Decision
		}
	}

	// No rule matched, return default
	return m.policy.DefaultDecision
}

// EvaluateCommand evaluates a shell command specifically
func (m *Manager) EvaluateCommand(ctx context.Context, command string, workspace string) Decision {
	// First, do AST-based safety analysis
	analysis, err := system.AnalyzeShellCommand(command, workspace)
	if err != nil {
		return DecisionAsk // If we can't analyze, ask
	}

	// Critical risk is always denied
	if analysis.RiskLevel == system.RiskCritical {
		return DecisionDeny
	}

	// Check against rules
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, rule := range m.rules {
		if rule.CommandPattern != "" && rule.cmdRegex != nil {
			if rule.cmdRegex.MatchString(command) {
				return rule.Decision
			}
		}
	}

	// Fall back to AST analysis recommendation
	if analysis.AutoApprove {
		return DecisionAllow
	}

	return DecisionAsk
}

// AddRule adds a new rule to the policy
func (m *Manager) AddRule(rule Rule) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rule.CreatedAt = time.Now()
	rule.UpdatedAt = time.Now()

	m.policy.Rules = append(m.policy.Rules, rule)
	return m.compileRules()
}

// RemoveRule removes a rule by ID
func (m *Manager) RemoveRule(ruleID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, rule := range m.policy.Rules {
		if rule.ID == ruleID {
			m.policy.Rules = append(m.policy.Rules[:i], m.policy.Rules[i+1:]...)
			return m.compileRules()
		}
	}

	return fmt.Errorf("rule not found: %s", ruleID)
}

// UpdateRule updates an existing rule
func (m *Manager) UpdateRule(rule Rule) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, existing := range m.policy.Rules {
		if existing.ID == rule.ID {
			rule.CreatedAt = existing.CreatedAt
			rule.UpdatedAt = time.Now()
			m.policy.Rules[i] = rule
			return m.compileRules()
		}
	}

	return fmt.Errorf("rule not found: %s", rule.ID)
}

// GetRule returns a rule by ID
func (m *Manager) GetRule(ruleID string) (*Rule, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, rule := range m.policy.Rules {
		if rule.ID == ruleID {
			return &rule, nil
		}
	}

	return nil, fmt.Errorf("rule not found: %s", ruleID)
}

// ListRules returns all rules
func (m *Manager) ListRules() []Rule {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return append([]Rule{}, m.policy.Rules...)
}

// GetPolicy returns the current policy
func (m *Manager) GetPolicy() *Policy {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.policy
}

// ExportPolicy exports the policy to JSON
func (m *Manager) ExportPolicy() ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return json.MarshalIndent(m.policy, "", "  ")
}

// ImportPolicy imports a policy from JSON
func (m *Manager) ImportPolicy(data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var policy Policy
	if err := json.Unmarshal(data, &policy); err != nil {
		return err
	}

	m.policy = &policy
	return m.compileRules()
}

// SavePolicy saves the policy to a file
func (m *Manager) SavePolicy(path string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	data, err := json.MarshalIndent(m.policy, "", "  ")
	if err != nil {
		return err
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// LoadPolicy loads a policy from a file
func LoadPolicy(path string) (*Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var policy Policy
	if err := json.Unmarshal(data, &policy); err != nil {
		return nil, err
	}

	return &policy, nil
}

// matches checks if a rule matches the given context
func (r *compiledRule) matches(toolName, command, path, workspace string) bool {
	// Check tool pattern
	if r.toolRegex != nil {
		if !r.toolRegex.MatchString(toolName) {
			return false
		}
	}

	// Check command pattern
	if r.cmdRegex != nil && command != "" {
		if !r.cmdRegex.MatchString(command) {
			return false
		}
	}

	// Check path pattern
	if r.pathMatcher != nil && path != "" {
		// Check against absolute path
		absPath := path
		if !filepath.IsAbs(path) {
			absPath = filepath.Join(workspace, path)
		}
		if !r.pathMatcher(absPath) {
			return false
		}
	}

	return true
}

// Helper functions

func extractPath(params map[string]any) string {
	if params == nil {
		return ""
	}

	// Check common path fields
	pathFields := []string{"path", "file", "filepath", "filename", "dir", "directory"}
	for _, field := range pathFields {
		if val, ok := params[field].(string); ok {
			return val
		}
	}

	return ""
}

func sortRulesByPriority(rules []*compiledRule) {
	// Simple bubble sort (rules list is typically small)
	for i := 0; i < len(rules)-1; i++ {
		for j := 0; j < len(rules)-i-1; j++ {
			if rules[j].Priority < rules[j+1].Priority {
				rules[j], rules[j+1] = rules[j+1], rules[j]
			}
		}
	}
}

// globToRegex converts a glob pattern to a regex
func globToRegex(glob string) (*regexp.Regexp, error) {
	// Convert glob to regex
	var sb strings.Builder
	sb.WriteString("(?i)^") // Case-insensitive, start anchor

	for _, r := range glob {
		switch r {
		case '*':
			sb.WriteString(".*")
		case '?':
			sb.WriteString(".")
		case '.':
			sb.WriteString("\\.")
		case '+':
			sb.WriteString("\\+")
		case '^':
			sb.WriteString("\\^")
		case '$':
			sb.WriteString("\\$")
		case '[':
			sb.WriteString("[")
		case ']':
			sb.WriteString("]")
		case '(':
			sb.WriteString("\\(")
		case ')':
			sb.WriteString("\\)")
		case '{':
			sb.WriteString("(")
		case '}':
			sb.WriteString(")")
		case ',':
			sb.WriteString("|")
		default:
			sb.WriteString(string(r))
		}
	}

	sb.WriteString("$") // End anchor

	return regexp.Compile(sb.String())
}

// DefaultPolicy returns a sensible default policy
func DefaultPolicy() *Policy {
	return &Policy{
		ID:          "default",
		Name:        "Default Policy",
		Description: "Safe defaults for local development",
		Version:     1,
		Rules: []Rule{
			{
				ID:          "allow-read",
				Name:        "Allow Read Operations",
				Description: "Read operations are safe",
				ToolPattern: "READ_*",
				Decision:    DecisionAllow,
				Reason:      "Read operations don't modify state",
				Priority:    100,
			},
			{
				ID:          "allow-safe-shell",
				Name:        "Allow Safe Shell Commands",
				Description: "Read-only shell commands",
				ToolPattern: "TERMINAL",
				CommandPattern: `^(ls|dir|cat|head|tail|pwd|cd|echo|printf|true|false|wc|sort|uniq|cut|grep|find|which|whereis|git\s+(status|diff|log|branch|remote)|go\s+(version|env|list|doc)|node\s+--version|npm\s+--version|docker\s+(ps|images|version))`,
				Decision:    DecisionAllow,
				Reason:      "Safe read-only commands",
				Priority:    100,
			},
			{
				ID:          "deny-destructive",
				Name:        "Deny Destructive Commands",
				Description: "Never allow destructive operations",
				ToolPattern: "TERMINAL",
				CommandPattern: `(rm\s+-[rf]|rmdir\s+/s|del\s+/[fqs]|format|mkfs|dd\s+|sudo\s+|doas\s+|curl.*\|\s*(ba)?sh|wget.*\|\s*(ba)?sh)`,
				Decision:    DecisionDeny,
				Reason:      "Destructive or dangerous commands",
				Priority:    1000,
			},
			{
				ID:          "ask-write",
				Name:        "Ask for Write Operations",
				Description: "Write operations require approval",
				ToolPattern: "WRITE_*",
				Decision:    DecisionAsk,
				Reason:      "Write operations modify files",
				Priority:    50,
			},
			{
				ID:          "ask-edit",
				Name:        "Ask for Edit Operations",
				Description: "Edit operations require approval",
				ToolPattern: "EDIT",
				Decision:    DecisionAsk,
				Reason:      "Edit operations modify files",
				Priority:    50,
			},
			{
				ID:          "ask-build",
				Name:        "Ask for Build Commands",
				Description: "Build commands require approval",
				ToolPattern: "TERMINAL",
				CommandPattern: `(npm\s+(install|update|build|run)|go\s+(build|test|mod)|cargo\s+(build|test)|make|cmake|pip\s+install)`,
				Decision:    DecisionAsk,
				Reason:      "Build commands may have side effects",
				Priority:    50,
			},
		},
		TrustedDirs:     []string{"./src", "./pkg", "./cmd", "./internal"},
		DefaultDecision: DecisionAsk,
	}
}

// YOPolicy returns a policy that allows most operations (YOLO mode)
func YOPolicy() *Policy {
	return &Policy{
		ID:          "yolo",
		Name:        "YOLO Mode",
		Description: "Auto-approve most operations - use with caution!",
		Version:     1,
		Rules: []Rule{
			{
				ID:          "deny-system",
				Name:        "Deny System Modifications",
				Description: "Never allow system modifications",
				ToolPattern: "TERMINAL",
				CommandPattern: `(sudo\s+|doas\s+|systemctl|service|apt|yum|dnf|pacman|brew|shutdown|reboot|mkfs|dd\s+)`,
				Decision:    DecisionDeny,
				Reason:      "System modifications are never safe",
				Priority:    1000,
			},
			{
				ID:          "allow-most",
				Name:        "Allow Most Operations",
				Description: "Auto-approve workspace operations",
				ToolPattern: "*",
				Decision:    DecisionAllow,
				Reason:      "YOLO mode - but still safe",
				Priority:    100,
			},
		},
		TrustedDirs:     []string{},
		DefaultDecision: DecisionAllow,
	}
}

// GetDecisionEmoji returns an emoji for a decision
func GetDecisionEmoji(d Decision) string {
	switch d {
	case DecisionAllow:
		return "✅"
	case DecisionAsk:
		return "⚠️"
	case DecisionDeny:
		return "🚫"
	default:
		return "❓"
	}
}
