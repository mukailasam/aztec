package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// StreamCallback is called for each chunk of streamed content
type StreamCallback func(chunk string) error

// ModelProvider defines the interface for LLM providers
type ModelProvider interface {
	// Chat sends a chat request with system and user messages
	Chat(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool) (*GenerationResult, error)
	// ChatStream sends a chat request and streams the response
	ChatStream(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool, callback StreamCallback) (*GenerationResult, error)
	// Generate sends a completion request
	Generate(ctx context.Context, model, prompt string, formatJSON bool) (*GenerationResult, error)
	// IsAvailable checks if the provider is reachable
	IsAvailable(ctx context.Context) bool
	// GetModelName returns the actual model name being used
	GetModelName() string
}

// ProviderType represents the type of provider
type ProviderType string

const (
	ProviderOllama   	ProviderType = "ollama"
	ProviderOpenAI   	ProviderType = "openai"
	ProviderVLLM     	ProviderType = "vllm"
	ProviderLMStudio 	ProviderType = "lmstudio"
	ProviderUniversal	ProviderType = "universal"
)

// GenerationResult holds the complete response with timing
type GenerationResult struct {
	Content      string
	Model        string
	Duration     time.Duration
	Tokens       int
	PromptTokens int
	CompletionTokens int
}

// ProviderFactory creates a provider based on configuration
type ProviderFactory struct{}

// NewProviderFactory creates a new provider factory
func NewProviderFactory() *ProviderFactory {
	return &ProviderFactory{}
}

// CreateProvider creates a provider based on type and configuration
func (f *ProviderFactory) CreateProvider(providerType ProviderType, baseURL, apiKey, model string) (ModelProvider, error) {
	switch providerType {
	case ProviderOllama:
		return NewOllamaProvider(baseURL, model), nil
	case ProviderOpenAI:
		return NewOpenAIProvider(baseURL, apiKey, model)
	case ProviderVLLM:
		return NewVLLMProvider(baseURL, apiKey, model)
	case ProviderLMStudio:
		return NewLMStudioProvider(baseURL, model)
	case ProviderUniversal:
		config := UniversalProviderConfig{
			BaseURL: baseURL,
			APIKey:  apiKey,
			Model:   model,
		}
		return NewUniversalProvider(config)
	default:
		return nil, fmt.Errorf("unknown provider type: %s", providerType)
	}
}

// ============================================================================
// Ollama Provider
// ============================================================================

// OllamaProvider implements ModelProvider for Ollama
type OllamaProvider struct {
	baseURL    string
	model      string
	httpClient *http.Client
	mu         sync.Mutex
}

// OllamaRequest represents the API request body
type OllamaRequest struct {
	Model     string   `json:"model"`
	Prompt    string   `json:"prompt"`
	Stream    bool     `json:"stream"`
	Format    string   `json:"format,omitempty"`
	KeepAlive string   `json:"keep_alive,omitempty"`
	Options   *Options `json:"options,omitempty"`
}

// Options holds generation parameters
type Options struct {
	Temperature float64 `json:"temperature,omitempty"`
	TopP        float64 `json:"top_p,omitempty"`
	NumPredict  int     `json:"num_predict,omitempty"`
}

// OllamaResponse represents the API response
type OllamaResponse struct {
	Model           string `json:"model"`
	Response        string `json:"response"`
	Done            bool   `json:"done"`
	CreatedAt       string `json:"created_at"`
	PromptEvalCount int    `json:"prompt_eval_count,omitempty"`
	EvalCount       int    `json:"eval_count,omitempty"`
}

// NewOllamaProvider creates a new Ollama provider
func NewOllamaProvider(baseURL, model string) *OllamaProvider {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}

	return &OllamaProvider{
		baseURL: baseURL,
		model:   model,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

// Chat generates a response using the chat API
func (p *OllamaProvider) Chat(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool) (*GenerationResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	startTime := time.Now()

	if model == "" {
		model = p.model
	}

	// Build the full prompt with system instruction
	fullPrompt := fmt.Sprintf("<|system|>\n%s\n<|user|>\n%s\n<|assistant|>\n", systemPrompt, userMessage)

	reqBody := OllamaRequest{
		Model:     model,
		Prompt:    fullPrompt,
		Stream:    false,
		Format:    "",
		KeepAlive: "5m",
		Options: &Options{
			Temperature: 0.7,
			TopP:        0.9,
		},
	}

	if formatJSON {
		reqBody.Format = "json"
	}

	reqData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/api/generate", bytes.NewReader(reqData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama API error (status %d): %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var ollamaResp OllamaResponse
	if err := json.Unmarshal(respBody, &ollamaResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &GenerationResult{
		Content:      ollamaResp.Response,
		Model:        ollamaResp.Model,
		Duration:     time.Since(startTime),
		Tokens:       ollamaResp.PromptEvalCount + ollamaResp.EvalCount,
		PromptTokens: ollamaResp.PromptEvalCount,
		CompletionTokens: ollamaResp.EvalCount,
	}, nil
}

// Generate performs a generation request
func (p *OllamaProvider) Generate(ctx context.Context, model, prompt string, formatJSON bool) (*GenerationResult, error) {
	return p.Chat(ctx, model, "", prompt, formatJSON)
}

// IsAvailable checks if Ollama is reachable
func (p *OllamaProvider) IsAvailable(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/api/tags", nil)
	if err != nil {
		return false
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK
}

// GetModelName returns the model name
func (p *OllamaProvider) GetModelName() string {
	return p.model
}

// IsModelAvailable checks if a specific model is available
func (p *OllamaProvider) IsModelAvailable(ctx context.Context, model string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/api/tags", nil)
	if err != nil {
		return false, err
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	var tagsResp struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}

	if err := json.Unmarshal(body, &tagsResp); err != nil {
		return false, err
	}

	for _, m := range tagsResp.Models {
		if m.Name == model || m.Name == model+":latest" {
			return true, nil
		}
	}

	return false, nil
}

// ============================================================================
// OpenAI-Compatible Provider (OpenAI, vLLM, LM Studio, etc.)
// ============================================================================

// OpenAIProvider implements ModelProvider for OpenAI-compatible APIs
type OpenAIProvider struct {
	baseURL    string
	apiKey     string
	model      string
	httpClient *http.Client
	mu         sync.Mutex
}

// OpenAIChatRequest represents the chat completion request
type OpenAIChatRequest struct {
	Model       string          `json:"model"`
	Messages    []ChatMessage   `json:"messages"`
	Temperature float64         `json:"temperature,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Stream      bool            `json:"stream"`
	ResponseFormat *ResponseFormat `json:"response_format,omitempty"`
}

// ChatMessage represents a chat message
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ResponseFormat specifies the response format
type ResponseFormat struct {
	Type string `json:"type"`
}

// OpenAIChatResponse represents the chat completion response
type OpenAIChatResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message ChatMessage `json:"message"`
		Delta   struct {
			Role    string `json:"role,omitempty"`
			Content string `json:"content,omitempty"`
		} `json:"delta,omitempty"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// NewOpenAIProvider creates a new OpenAI-compatible provider
func NewOpenAIProvider(baseURL, apiKey, model string) (*OpenAIProvider, error) {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}

	// Try to get API key from environment if not provided
	if apiKey == "" {
		apiKey = os.Getenv("OPENAI_API_KEY")
	}

	if apiKey == "" {
		return nil, fmt.Errorf("OpenAI API key is required (set via config or OPENAI_API_KEY env var)")
	}

	return &OpenAIProvider{
		baseURL: baseURL,
		apiKey:  apiKey,
		model:   model,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}, nil
}

// NewVLLMProvider creates a new vLLM provider
func NewVLLMProvider(baseURL, apiKey, model string) (*OpenAIProvider, error) {
	if baseURL == "" {
		baseURL = "http://localhost:8000/v1"
	}
	return NewOpenAIProvider(baseURL, apiKey, model)
}

// NewLMStudioProvider creates a new LM Studio provider
func NewLMStudioProvider(baseURL, model string) (*OpenAIProvider, error) {
	if baseURL == "" {
		baseURL = "http://localhost:1234/v1"
	}
	// LM Studio doesn't require API key
	return NewOpenAIProvider(baseURL, "", model)
}

// Chat generates a response using the OpenAI chat completion API
func (p *OpenAIProvider) Chat(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool) (*GenerationResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	startTime := time.Now()

	if model == "" {
		model = p.model
	}

	messages := []ChatMessage{
		{Role: "user", Content: userMessage},
	}

	// Prepend system message if provided
	if systemPrompt != "" {
		messages = append([]ChatMessage{{Role: "system", Content: systemPrompt}}, messages...)
	}

	reqBody := OpenAIChatRequest{
		Model:       model,
		Messages:    messages,
		Temperature: 0.7,
		MaxTokens:   8192,
		Stream:      false,
	}

	if formatJSON {
		reqBody.ResponseFormat = &ResponseFormat{Type: "json_object"}
	}

	reqData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(reqData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var openaiResp OpenAIChatResponse
	if err := json.Unmarshal(respBody, &openaiResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(openaiResp.Choices) == 0 {
		return nil, fmt.Errorf("no choices in response")
	}

	return &GenerationResult{
		Content:      openaiResp.Choices[0].Message.Content,
		Model:        openaiResp.Model,
		Duration:     time.Since(startTime),
		Tokens:       openaiResp.Usage.TotalTokens,
		PromptTokens: openaiResp.Usage.PromptTokens,
		CompletionTokens: openaiResp.Usage.CompletionTokens,
	}, nil
}

// Generate performs a generation request (uses chat API for OpenAI-compatible)
func (p *OpenAIProvider) Generate(ctx context.Context, model, prompt string, formatJSON bool) (*GenerationResult, error) {
	return p.Chat(ctx, model, "", prompt, formatJSON)
}

// IsAvailable checks if the API is reachable
func (p *OpenAIProvider) IsAvailable(ctx context.Context) bool {
	// Simple health check - try to list models
	req, err := http.NewRequestWithContext(ctx, "GET", p.baseURL+"/models", nil)
	if err != nil {
		return false
	}

	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK
}

// GetModelName returns the model name
func (p *OpenAIProvider) GetModelName() string {
	return p.model
}
