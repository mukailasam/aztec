package config

import (
)

// Config represents the complete Aztec configuration
type Config struct {
	Model        ModelConfig        `json:"model"`
	Providers    ProvidersConfig    `json:"providers"`
	Tools        ToolsConfig        `json:"tools"`
	UI           UIConfig           `json:"ui"`
	Security     SecurityConfig     `json:"security"`
	Advanced     AdvancedConfig     `json:"advanced"`
	MCP          *MCPConfig         `json:"mcp,omitempty"`
	Env          map[string]string  `json:"env,omitempty"`
}

// ModelConfig holds the active model configuration
type ModelConfig struct {
	Name        string  `json:"name"`
	Provider    string  `json:"provider"` // "ollama", "openai", "vllm", "lmstudio"
	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
}

// ProvidersConfig holds all provider configurations
type ProvidersConfig struct {
	Ollama    *OllamaProviderConfig    `json:"ollama,omitempty"`
	OpenAI    *OpenAIProviderConfig    `json:"openai,omitempty"`
	VLLM      *VLLMProviderConfig      `json:"vllm,omitempty"`
	LMStudio  *LMStudioProviderConfig  `json:"lmstudio,omitempty"`
	Universal *UniversalProviderConfig `json:"universal,omitempty"`
}

// OllamaProviderConfig configures local Ollama provider
type OllamaProviderConfig struct {
	BaseURL   string `json:"base_url,omitempty"` // Default: http://localhost:11434
	Timeout   int    `json:"timeout,omitempty"`  // Seconds, default: 300
	KeepAlive string `json:"keep_alive,omitempty"` // How long to keep model loaded (e.g., "5m")
}

// OpenAIProviderConfig configures OpenAI-compatible API
type OpenAIProviderConfig struct {
	BaseURL string `json:"base_url,omitempty"` // Default: https://api.openai.com/v1
	APIKey  string `json:"api_key,omitempty"`  // Can also use env var
	APIKeyEnv string `json:"api_key_env,omitempty"` // Env var name (default: OPENAI_API_KEY)
}

// VLLMProviderConfig configures vLLM server
type VLLMProviderConfig struct {
	BaseURL string `json:"base_url,omitempty"` // Default: http://localhost:8000/v1
	APIKey  string `json:"api_key,omitempty"`  // Optional API key
	APIKeyEnv string `json:"api_key_env,omitempty"`
}

// LMStudioProviderConfig configures LM Studio local server
type LMStudioProviderConfig struct {
	BaseURL string `json:"base_url,omitempty"` // Default: http://localhost:1234/v1
}

// UniversalProviderConfig configures any OpenAI-compatible API
type UniversalProviderConfig struct {
	BaseURL     string            `json:"base_url,omitempty"` // Default: https://api.openai.com/v1
	APIKey      string            `json:"api_key,omitempty"`  // Can also use env var
	APIKeyEnv   string            `json:"api_key_env,omitempty"` // Env var name (default: OPENAI_API_KEY)
	Model       string            `json:"model"`              // Model name
	Headers     map[string]string `json:"headers,omitempty"`  // Custom headers
	Timeout     int               `json:"timeout,omitempty"`  // Seconds, default: 300
	MaxTokens   int               `json:"max_tokens,omitempty"` // Default: 8192
	Temperature float64           `json:"temperature,omitempty"` // Default: 0.7
}

// ToolsConfig configures tool behavior
type ToolsConfig struct {
	AutoApprove []string `json:"auto_approve,omitempty"` // Tools to auto-approve
	Timeout     int      `json:"timeout,omitempty"`      // Default tool timeout in seconds
	Workspace   string   `json:"workspace,omitempty"`    // Default workspace root
}

// UIConfig configures terminal UI
type UIConfig struct {
	Colors      bool   `json:"colors,omitempty"`       // Enable colors (default: true)
	Splash      bool   `json:"splash,omitempty"`       // Show splash screen (default: true)
	Verbose     bool   `json:"verbose,omitempty"`      // Verbose output (default: false)
	ShowThought bool   `json:"show_thought,omitempty"` // Show agent thoughts (default: true)
}

// SecurityConfig configures security settings
type SecurityConfig struct {
	RequireConfirmation bool     `json:"require_confirmation,omitempty"` // Require y/n for destructive ops
	SafeOnly            bool     `json:"safe_only,omitempty"`            // Only allow safe operations
	AllowedDirectories  []string `json:"allowed_directories,omitempty"`  // Restrict to these dirs
	BlockedCommands     []string `json:"blocked_commands,omitempty"`     // Never allow these commands
}

// AdvancedConfig holds advanced settings
type AdvancedConfig struct {
	Debug              bool   `json:"debug,omitempty"`                // Enable debug logging
	LogFile            string `json:"log_file,omitempty"`             // Path to log file
	MaxHistoryLength   int    `json:"max_history_length,omitempty"`   // Max conversation turns
	CompressionThreshold int  `json:"compression_threshold,omitempty"` // Compress after N turns
	SessionPersistence bool   `json:"session_persistence,omitempty"`  // Save/restore sessions
}

// MCPConfig configures Model Context Protocol
type MCPConfig struct {
	Enabled bool                `json:"enabled,omitempty"` // Enable MCP support
	Servers []*MCPServerConfig  `json:"servers,omitempty"` // Configured MCP servers
}

// MCPServerConfig configures an MCP server connection
type MCPServerConfig struct {
	Name    string            `json:"name"`              // Server name
	Type    string            `json:"type"`              // "stdio" or "http"
	Command string            `json:"command,omitempty"` // Command for stdio
	Args    []string          `json:"args,omitempty"`    // Args for stdio
	Env     []string          `json:"env,omitempty"`     // Env vars for stdio
	URL     string            `json:"url,omitempty"`     // URL for HTTP
	Headers map[string]string `json:"headers,omitempty"` // HTTP headers
	Timeout int               `json:"timeout,omitempty"` // Timeout in seconds
	Trust   string            `json:"trust,omitempty"`   // "full", "limited", "none"
}

// ApprovalMode represents the approval mode for tool execution
type ApprovalMode string

const (
	ApprovalModeConfirm ApprovalMode = "confirm" // Ask for each action
	ApprovalModeAuto    ApprovalMode = "auto"    // Smart approval based on risk
	ApprovalModeYOLO    ApprovalMode = "yolo"    // Auto-approve everything
)

// DefaultConfig returns a configuration with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		Model: ModelConfig{
			Name:        "qwen3.5:9b",
			Provider:    "ollama",
			Temperature: 0.7,
			MaxTokens:   8192,
		},
		Providers: ProvidersConfig{
			Ollama: &OllamaProviderConfig{
				BaseURL:   "http://localhost:11434",
				Timeout:   300,
				KeepAlive: "5m",
			},
		},
		Tools: ToolsConfig{
			Timeout:   60,
			Workspace: "",
		},
		UI: UIConfig{
			Colors:      true,
			Splash:      true,
			Verbose:     false,
			ShowThought: true,
		},
		Security: SecurityConfig{
			RequireConfirmation: true,
			SafeOnly:            false,
			BlockedCommands:     []string{"rm -rf /", "format", "del /F /S /Q C:\\*.*"},
		},
		Advanced: AdvancedConfig{
			Debug:              false,
			MaxHistoryLength:   100,
			CompressionThreshold: 50,
			SessionPersistence: false,
		},
	}
}
