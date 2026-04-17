package main

import (
	"context"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/user/aztec/internal/config"
	"github.com/user/aztec/internal/provider"
	"github.com/user/aztec/internal/tui"
)

const Version = "4.0.0"

func main() {
	// Parse CLI flags
	cliConfig := parseFlags()

	// Load configuration
	cfgLoader := config.NewLoader()
	cfg, err := cfgLoader.Load(cliConfig.Workspace)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading configuration: %v\n", err)
		os.Exit(1)
	}

	// Override with CLI flags
	if cliConfig.Model != "" {
		cfg.Model.Name = cliConfig.Model
	}
	if cliConfig.Provider != "" {
		cfg.Model.Provider = cliConfig.Provider
	}

	// CRITICAL: Check model availability BEFORE starting TUI
	if err := checkModelAvailability(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error: %v\n\n", err)
		fmt.Fprintf(os.Stderr, "Solutions:\n")
		fmt.Fprintf(os.Stderr, "  1. Start your model provider (e.g., 'ollama serve')\n")
		fmt.Fprintf(os.Stderr, "  2. Pull the model: 'ollama pull %s'\n", cfg.Model.Name)
		fmt.Fprintf(os.Stderr, "  3. Check provider URL in config\n")
		fmt.Fprintf(os.Stderr, "  4. Use a different model: 'aztec -m <model-name>'\n")
		os.Exit(1)
	}

	// Get workspace directory
	workspace := cfg.Tools.Workspace
	if workspace == "" {
		workspace, err = os.Getwd()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to get working directory: %v\n", err)
			os.Exit(1)
		}
	}

	// Create and run TUI with engine integration
	model := tui.NewModel(
		workspace,
		cfg.Model.Name,
		cfg.Model.Provider,
		cfg,
	)
	p := tea.NewProgram(model)

	// Start the TUI
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}

	// Shutdown and show summary
	model.Shutdown()
}

// checkModelAvailability verifies the model provider is reachable and model exists
func checkModelAvailability(cfg *config.Config) error {
	// Create provider to check availability
	providerFactory := provider.NewProviderFactory()

	baseURL := getProviderBaseURL(cfg)
	apiKey := getProviderAPIKey(cfg)

	// For universal provider, use full config
	var modelProvider provider.ModelProvider
	var err error
	
	if cfg.Model.Provider == "universal" && cfg.Providers.Universal != nil {
		universalCfg := provider.UniversalProviderConfig{
			BaseURL:     baseURL,
			APIKey:      apiKey,
			APIKeyEnv:   cfg.Providers.Universal.APIKeyEnv,
			Model:       cfg.Model.Name,
			Headers:     cfg.Providers.Universal.Headers,
			Timeout:     time.Duration(cfg.Providers.Universal.Timeout) * time.Second,
			MaxTokens:   cfg.Providers.Universal.MaxTokens,
			Temperature: cfg.Providers.Universal.Temperature,
		}
		modelProvider, err = provider.NewUniversalProvider(universalCfg)
	} else {
		modelProvider, err = providerFactory.CreateProvider(
			provider.ProviderType(cfg.Model.Provider),
			baseURL,
			apiKey,
			cfg.Model.Name,
		)
	}
	
	if err != nil {
		return fmt.Errorf("failed to create provider: %w", err)
	}

	// Check if provider is reachable
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if !modelProvider.IsAvailable(ctx) {
		return fmt.Errorf("provider '%s' is not reachable at %s - make sure it's running", cfg.Model.Provider, baseURL)
	}

	// For Ollama, also check if model exists
	if cfg.Model.Provider == "ollama" {
		if ollamaProvider, ok := modelProvider.(*provider.OllamaProvider); ok {
			available, err := ollamaProvider.IsModelAvailable(ctx, cfg.Model.Name)
			if err != nil {
				return fmt.Errorf("failed to check model availability: %w", err)
			}
			if !available {
				return fmt.Errorf("model '%s' not found - run 'ollama pull %s'", cfg.Model.Name, cfg.Model.Name)
			}
		}
	}

	return nil
}

// getProviderBaseURL returns the appropriate base URL for the provider
func getProviderBaseURL(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "ollama":
		if cfg.Providers.Ollama != nil {
			return cfg.Providers.Ollama.BaseURL
		}
		return "http://localhost:11434"
	case "openai":
		if cfg.Providers.OpenAI != nil {
			return cfg.Providers.OpenAI.BaseURL
		}
		return "https://api.openai.com/v1"
	case "vllm":
		if cfg.Providers.VLLM != nil {
			return cfg.Providers.VLLM.BaseURL
		}
		return "http://localhost:8000/v1"
	case "lmstudio":
		if cfg.Providers.LMStudio != nil {
			return cfg.Providers.LMStudio.BaseURL
		}
		return "http://localhost:1234/v1"
	case "universal":
		if cfg.Providers.Universal != nil {
			return cfg.Providers.Universal.BaseURL
		}
		return "https://api.openai.com/v1"
	default:
		return "http://localhost:11434"
	}
}

// getProviderAPIKey returns the appropriate API key for the provider
func getProviderAPIKey(cfg *config.Config) string {
	switch cfg.Model.Provider {
	case "openai", "vllm", "universal":
		if cfg.Providers.OpenAI != nil && cfg.Providers.OpenAI.APIKey != "" {
			return cfg.Providers.OpenAI.APIKey
		}
		if cfg.Providers.Universal != nil && cfg.Providers.Universal.APIKey != "" {
			return cfg.Providers.Universal.APIKey
		}
		return os.Getenv("OPENAI_API_KEY")
	default:
		return ""
	}
}

// CLIConfig holds command-line configuration
type CLIConfig struct {
	Workspace    string
	Model        string
	Provider     string
	ApprovalMode string
	Verbose      bool
	NoColor      bool
	Help         bool
	Version      bool
}

// parseFlags parses command-line arguments
func parseFlags() *CLIConfig {
	cfg := &CLIConfig{}

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-w", "--workspace":
			if i+1 < len(args) {
				cfg.Workspace = args[i+1]
				i++
			}
		case "-m", "--model":
			if i+1 < len(args) {
				cfg.Model = args[i+1]
				i++
			}
		case "-p", "--provider":
			if i+1 < len(args) {
				cfg.Provider = args[i+1]
				i++
			}
		case "--approval":
			if i+1 < len(args) {
				cfg.ApprovalMode = args[i+1]
				i++
			}
		case "-v", "--verbose":
			cfg.Verbose = true
		case "--no-color":
			cfg.NoColor = true
		case "-h", "--help":
			cfg.Help = true
		case "--version":
			cfg.Version = true
		}
	}

	if cfg.Help {
		printHelp()
		os.Exit(0)
	}

	if cfg.Version {
		fmt.Printf("Aztec v%s\n", Version)
		os.Exit(0)
	}

	return cfg
}

// printHelp displays CLI help
func printHelp() {
	help := `Aztec v7.0 - Privacy-First Agentic Runtime with TUI

USAGE:
    aztec [OPTIONS]

OPTIONS:
    -w, --workspace <DIR>    Set workspace directory
    -m, --model <NAME>       Set model name
    -p, --provider <TYPE>    Set provider type (ollama, openai, vllm, lmstudio, universal)
    --approval <MODE>        Set approval mode (confirm, auto, yolo)
    -v, --verbose            Enable verbose output
    --no-color               Disable colored output
    -h, --help               Print help information
    --version                Print version information

PROVIDERS:
    ollama      - Local Ollama server (http://localhost:11434)
    openai      - OpenAI API (https://api.openai.com/v1)
    vllm        - Self-hosted vLLM server
    lmstudio    - LM Studio local server
    universal   - Any OpenAI-compatible API (OpenRouter, Groq, Together, etc.)

TUI CONTROLS:
    @              Trigger file autocomplete
    Tab            Autocomplete selected suggestion
    ↑/↓            Navigate suggestions
    →              Drill into directory
    ←              Go to parent directory
    Enter          Submit message
    Ctrl+C         Quit

EXAMPLES:
    aztec
    aztec -m qwen2.5-coder:7b
    aztec --provider openai -m gpt-4o
    aztec --provider universal -m google/gemini-2.0-flash
    aztec --provider groq -m llama-3.3-70b-versatile
`
	fmt.Println(help)
}
