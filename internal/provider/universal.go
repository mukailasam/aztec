package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// UniversalProviderConfig holds configuration for the universal provider
type UniversalProviderConfig struct {
	BaseURL      string            `json:"base_url"`
	APIKeyEnv    string            `json:"api_key_env"`
	APIKey       string            `json:"api_key,omitempty"` // Direct key (optional)
	Model        string            `json:"model"`
	Headers      map[string]string `json:"headers,omitempty"`
	Timeout      time.Duration     `json:"timeout,omitempty"`
	MaxTokens    int               `json:"max_tokens,omitempty"`
	Temperature  float64           `json:"temperature,omitempty"`
}

// UniversalProvider implements ModelProvider for any OpenAI-compatible API
type UniversalProvider struct {
	config     UniversalProviderConfig
	apiKey     string
	httpClient *http.Client
	mu         sync.Mutex
}

// NewUniversalProvider creates a new universal provider
func NewUniversalProvider(config UniversalProviderConfig) (*UniversalProvider, error) {
	// Set defaults
	if config.BaseURL == "" {
		config.BaseURL = "https://api.openai.com/v1"
	}
	if config.Timeout == 0 {
		config.Timeout = 5 * time.Minute
	}
	if config.MaxTokens == 0 {
		config.MaxTokens = 8192
	}
	if config.Temperature == 0 {
		config.Temperature = 0.7
	}

	// Get API key
	apiKey := config.APIKey
	if apiKey == "" {
		envVar := config.APIKeyEnv
		if envVar == "" {
			envVar = "OPENAI_API_KEY"
		}
		apiKey = os.Getenv(envVar)
	}

	// Remove trailing slashes from base URL
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")

	return &UniversalProvider{
		config: config,
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: config.Timeout,
		},
	}, nil
}

// Chat sends a chat request with system and user messages
func (p *UniversalProvider) Chat(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool) (*GenerationResult, error) {
	return p.chatInternal(ctx, model, systemPrompt, userMessage, formatJSON, false, nil)
}

// ChatStream sends a chat request and streams the response
func (p *UniversalProvider) ChatStream(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool, callback StreamCallback) (*GenerationResult, error) {
	if callback == nil {
		return p.Chat(ctx, model, systemPrompt, userMessage, formatJSON)
	}
	return p.chatInternal(ctx, model, systemPrompt, userMessage, formatJSON, true, callback)
}

// Generate sends a completion request (delegates to Chat)
func (p *UniversalProvider) Generate(ctx context.Context, model, prompt string, formatJSON bool) (*GenerationResult, error) {
	return p.Chat(ctx, model, "", prompt, formatJSON)
}

// chatInternal handles both streaming and non-streaming requests
func (p *UniversalProvider) chatInternal(
	ctx context.Context,
	model, systemPrompt, userMessage string,
	formatJSON bool,
	stream bool,
	callback StreamCallback,
) (*GenerationResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	startTime := time.Now()

	if model == "" {
		model = p.config.Model
	}

	// Build messages
	messages := []ChatMessage{
		{Role: "user", Content: userMessage},
	}
	if systemPrompt != "" {
		messages = append([]ChatMessage{{Role: "system", Content: systemPrompt}}, messages...)
	}

	// Build request
	reqBody := OpenAIChatRequest{
		Model:       model,
		Messages:    messages,
		Temperature: p.config.Temperature,
		MaxTokens:   p.config.MaxTokens,
		Stream:      stream,
	}

	if formatJSON {
		reqBody.ResponseFormat = &ResponseFormat{Type: "json_object"}
	}

	reqData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create request
	url := p.config.BaseURL + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(reqData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	for k, v := range p.config.Headers {
		req.Header.Set(k, v)
	}

	// Send request
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// Handle response
	if stream {
		return p.handleStreamResponse(resp, callback, startTime, model)
	}
	return p.handleNonStreamResponse(resp, startTime, model)
}

// handleStreamResponse processes streaming SSE response
func (p *UniversalProvider) handleStreamResponse(
	resp *http.Response,
	callback StreamCallback,
	startTime time.Time,
	model string,
) (*GenerationResult, error) {
	var fullContent bytes.Buffer
	var totalPromptTokens, totalCompletionTokens int

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()

		// Skip data prefix
		if len(line) < 6 || line[:6] != "data: " {
			continue
		}

		data := line[6:]

		// Check for end of stream
		if data == "[DONE]" {
			break
		}

		var chunkResp OpenAIChatResponse
		if err := json.Unmarshal([]byte(data), &chunkResp); err != nil {
			continue // Skip malformed lines
		}

		if len(chunkResp.Choices) > 0 {
			chunk := chunkResp.Choices[0].Delta.Content
			if chunk != "" {
				fullContent.WriteString(chunk)

				if callback != nil {
					if err := callback(chunk); err != nil {
						return nil, fmt.Errorf("callback error: %w", err)
					}
				}
			}

			// Accumulate token usage from last chunk
			if chunkResp.Usage.TotalTokens > 0 {
				totalPromptTokens = chunkResp.Usage.PromptTokens
				totalCompletionTokens = chunkResp.Usage.CompletionTokens
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading stream: %w", err)
	}

	return &GenerationResult{
		Content:          fullContent.String(),
		Model:            model,
		Duration:         time.Since(startTime),
		Tokens:           totalPromptTokens + totalCompletionTokens,
		PromptTokens:     totalPromptTokens,
		CompletionTokens: totalCompletionTokens,
	}, nil
}

// handleNonStreamResponse processes non-streaming JSON response
func (p *UniversalProvider) handleNonStreamResponse(
	resp *http.Response,
	startTime time.Time,
	model string,
) (*GenerationResult, error) {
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
		Content:          openaiResp.Choices[0].Message.Content,
		Model:            openaiResp.Model,
		Duration:         time.Since(startTime),
		Tokens:           openaiResp.Usage.TotalTokens,
		PromptTokens:     openaiResp.Usage.PromptTokens,
		CompletionTokens: openaiResp.Usage.CompletionTokens,
	}, nil
}

// IsAvailable checks if the API is reachable
func (p *UniversalProvider) IsAvailable(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, "GET", p.config.BaseURL+"/models", nil)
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
func (p *UniversalProvider) GetModelName() string {
	return p.config.Model
}

// GetProviderInfo returns information about the provider
func (p *UniversalProvider) GetProviderInfo() ProviderInfo {
	return ProviderInfo{
		Type:    "universal",
		BaseURL: p.config.BaseURL,
		Model:   p.config.Model,
	}
}

// ProviderInfo contains information about a provider
type ProviderInfo struct {
	Type    string `json:"type"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}
