package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Loader handles loading configuration from multiple sources
type Loader struct {
	config *Config
}

// NewLoader creates a new configuration loader
func NewLoader() *Loader {
	return &Loader{
		config: DefaultConfig(),
	}
}

// Load loads configuration from all sources in order of priority:
// 1. Default values
// 2. User settings (~/.aztec/settings.json)
// 3. Project settings (.aztec/settings.json in workspace)
// 4. Environment variables
// 5. CLI overrides
func (l *Loader) Load(workspace string) (*Config, error) {
	// Load user settings
	userConfig, err := l.loadUserSettings()
	if err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Warning: Error loading user settings: %v\n", err)
	}
	if userConfig != nil {
		l.mergeConfig(userConfig)
	}

	// Load project settings
	if workspace != "" {
		projectConfig, err := l.loadProjectSettings(workspace)
		if err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "Warning: Error loading project settings: %v\n", err)
		}
		if projectConfig != nil {
			l.mergeConfig(projectConfig)
		}
	}

	// Apply environment variable overrides
	l.applyEnvOverrides()

	// Set default workspace if not set
	if l.config.Tools.Workspace == "" {
		l.config.Tools.Workspace = workspace
	}

	return l.config, nil
}

// loadUserSettings loads ~/.aztec/settings.json
func (l *Loader) loadUserSettings() (*Config, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	configPath := filepath.Join(homeDir, ".aztec", "settings.json")
	return l.loadFromFile(configPath)
}

// loadProjectSettings loads .aztec/settings.json from workspace
func (l *Loader) loadProjectSettings(workspace string) (*Config, error) {
	configPath := filepath.Join(workspace, ".aztec", "settings.json")
	return l.loadFromFile(configPath)
}

// loadFromFile loads configuration from a specific file
func (l *Loader) loadFromFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("invalid JSON in %s: %w", path, err)
	}

	return &config, nil
}

// mergeConfig merges source config into base config (source takes precedence)
func (l *Loader) mergeConfig(source *Config) {
	// Merge model config
	if source.Model.Name != "" {
		l.config.Model.Name = source.Model.Name
	}
	if source.Model.Provider != "" {
		l.config.Model.Provider = source.Model.Provider
	}
	if source.Model.Temperature != 0 {
		l.config.Model.Temperature = source.Model.Temperature
	}
	if source.Model.MaxTokens != 0 {
		l.config.Model.MaxTokens = source.Model.MaxTokens
	}

	// Merge providers
	if source.Providers.Ollama != nil {
		if source.Providers.Ollama.BaseURL != "" {
			l.config.Providers.Ollama.BaseURL = source.Providers.Ollama.BaseURL
		}
		if source.Providers.Ollama.Timeout != 0 {
			l.config.Providers.Ollama.Timeout = source.Providers.Ollama.Timeout
		}
		if source.Providers.Ollama.KeepAlive != "" {
			l.config.Providers.Ollama.KeepAlive = source.Providers.Ollama.KeepAlive
		}
	}

	if source.Providers.OpenAI != nil {
		if source.Providers.OpenAI.BaseURL != "" {
			l.config.Providers.OpenAI.BaseURL = source.Providers.OpenAI.BaseURL
		}
		if source.Providers.OpenAI.APIKey != "" {
			l.config.Providers.OpenAI.APIKey = source.Providers.OpenAI.APIKey
		}
		if source.Providers.OpenAI.APIKeyEnv != "" {
			l.config.Providers.OpenAI.APIKeyEnv = source.Providers.OpenAI.APIKeyEnv
		}
	}

	if source.Providers.VLLM != nil {
		if source.Providers.VLLM.BaseURL != "" {
			l.config.Providers.VLLM.BaseURL = source.Providers.VLLM.BaseURL
		}
		if source.Providers.VLLM.APIKey != "" {
			l.config.Providers.VLLM.APIKey = source.Providers.VLLM.APIKey
		}
		if source.Providers.VLLM.APIKeyEnv != "" {
			l.config.Providers.VLLM.APIKeyEnv = source.Providers.VLLM.APIKeyEnv
		}
	}

	if source.Providers.LMStudio != nil {
		if source.Providers.LMStudio.BaseURL != "" {
			l.config.Providers.LMStudio.BaseURL = source.Providers.LMStudio.BaseURL
		}
	}

	// Merge tools config
	if len(source.Tools.AutoApprove) > 0 {
		l.config.Tools.AutoApprove = source.Tools.AutoApprove
	}
	if source.Tools.Timeout != 0 {
		l.config.Tools.Timeout = source.Tools.Timeout
	}
	if source.Tools.Workspace != "" {
		l.config.Tools.Workspace = source.Tools.Workspace
	}

	// Merge UI config
	l.config.UI.Colors = source.UI.Colors || l.config.UI.Colors
	l.config.UI.Splash = source.UI.Splash || l.config.UI.Splash
	l.config.UI.Verbose = source.UI.Verbose || l.config.UI.Verbose
	l.config.UI.ShowThought = source.UI.ShowThought || l.config.UI.ShowThought

	// Merge security config
	if len(source.Security.AllowedDirectories) > 0 {
		l.config.Security.AllowedDirectories = source.Security.AllowedDirectories
	}
	if len(source.Security.BlockedCommands) > 0 {
		l.config.Security.BlockedCommands = source.Security.BlockedCommands
	}
	l.config.Security.RequireConfirmation = source.Security.RequireConfirmation
	l.config.Security.SafeOnly = source.Security.SafeOnly

	// Merge advanced config
	l.config.Advanced.Debug = source.Advanced.Debug || l.config.Advanced.Debug
	if source.Advanced.LogFile != "" {
		l.config.Advanced.LogFile = source.Advanced.LogFile
	}
	if source.Advanced.MaxHistoryLength != 0 {
		l.config.Advanced.MaxHistoryLength = source.Advanced.MaxHistoryLength
	}
	if source.Advanced.CompressionThreshold != 0 {
		l.config.Advanced.CompressionThreshold = source.Advanced.CompressionThreshold
	}
	l.config.Advanced.SessionPersistence = source.Advanced.SessionPersistence || l.config.Advanced.SessionPersistence

	// Merge environment variables
	if source.Env != nil {
		if l.config.Env == nil {
			l.config.Env = make(map[string]string)
		}
		for k, v := range source.Env {
			l.config.Env[k] = v
		}
	}
}

// applyEnvOverrides applies environment variable overrides
func (l *Loader) applyEnvOverrides() {
	// Model configuration
	if env := os.Getenv("AZTEC_MODEL"); env != "" {
		l.config.Model.Name = env
	}
	if env := os.Getenv("AZTEC_PROVIDER"); env != "" {
		l.config.Model.Provider = env
	}
	if env := os.Getenv("AZTEC_TEMPERATURE"); env != "" {
		if temp := parseFloat(env); temp != 0 {
			l.config.Model.Temperature = temp
		}
	}

	// Provider URLs
	if env := os.Getenv("OLLAMA_HOST"); env != "" {
		l.config.Providers.Ollama.BaseURL = normalizeOllamaURL(env)
	}
	if env := os.Getenv("OPENAI_API_KEY"); env != "" && l.config.Providers.OpenAI != nil {
		l.config.Providers.OpenAI.APIKey = env
	}
	if env := os.Getenv("OPENAI_BASE_URL"); env != "" && l.config.Providers.OpenAI != nil {
		l.config.Providers.OpenAI.BaseURL = env
	}

	// UI overrides
	if env := os.Getenv("AZTEC_NO_COLOR"); env != "" {
		l.config.UI.Colors = false
	}
	if env := os.Getenv("AZTEC_VERBOSE"); env != "" {
		l.config.UI.Verbose = true
	}

	// Debug mode
	if env := os.Getenv("AZTEC_DEBUG"); env != "" {
		l.config.Advanced.Debug = true
	}
}

// GetConfig returns the loaded configuration
func (l *Loader) GetConfig() *Config {
	return l.config
}

// SaveUserSettings saves configuration to user settings file
func (l *Loader) SaveUserSettings() error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	configDir := filepath.Join(homeDir, ".aztec")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}

	configPath := filepath.Join(configDir, "settings.json")
	return l.saveToFile(configPath)
}

// saveToFile saves configuration to a specific file
func (l *Loader) saveToFile(path string) error {
	data, err := json.MarshalIndent(l.config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// GetConfigDir returns the user configuration directory
func GetConfigDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".aztec"), nil
}

// GetConfigPath returns the path to user settings file
func GetConfigPath() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "settings.json"), nil
}

// Helper functions

func parseFloat(s string) float64 {
	var result float64
	fmt.Sscanf(s, "%f", &result)
	return result
}

func normalizeOllamaURL(url string) string {
	if strings.HasPrefix(url, "http") {
		return url
	}
	return "http://" + url
}

// GetDefaultEditor returns the default editor for the platform
func GetDefaultEditor() string {
	if editor := os.Getenv("EDITOR"); editor != "" {
		return editor
	}

	switch runtime.GOOS {
	case "windows":
		return "notepad"
	case "darwin":
		return "nano"
	default:
		return "nano"
	}
}
