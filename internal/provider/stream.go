package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ChatStream sends a chat request and streams the response
func (p *OllamaProvider) ChatStream(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool, callback StreamCallback) (*GenerationResult, error) {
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
		Stream:    true, // Enable streaming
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

	// Read streaming response
	var fullContent bytes.Buffer
	var totalPromptTokens, totalCompletionTokens int

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Bytes()
		
		var ollamaResp OllamaResponse
		if err := json.Unmarshal(line, &ollamaResp); err != nil {
			continue // Skip malformed lines
		}

		// Accumulate content
		fullContent.WriteString(ollamaResp.Response)
		totalPromptTokens += ollamaResp.PromptEvalCount
		totalCompletionTokens += ollamaResp.EvalCount

		// Call callback with chunk
		if callback != nil && ollamaResp.Response != "" {
			if err := callback(ollamaResp.Response); err != nil {
				return nil, fmt.Errorf("callback error: %w", err)
			}
		}

		// Check if done
		if ollamaResp.Done {
			break
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading stream: %w", err)
	}

	return &GenerationResult{
		Content:      fullContent.String(),
		Model:        model,
		Duration:     time.Since(startTime),
		Tokens:       totalPromptTokens + totalCompletionTokens,
		PromptTokens: totalPromptTokens,
		CompletionTokens: totalCompletionTokens,
	}, nil
}

// ChatStream sends a chat request and streams the response for OpenAI-compatible providers
func (p *OpenAIProvider) ChatStream(ctx context.Context, model, systemPrompt, userMessage string, formatJSON bool, callback StreamCallback) (*GenerationResult, error) {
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
		Stream:      true, // Enable streaming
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

	// Read streaming response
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

		if len(chunkResp.Choices) > 0 && chunkResp.Choices[0].Delta.Content != "" {
			chunk := chunkResp.Choices[0].Delta.Content
			fullContent.WriteString(chunk)

			// Call callback with chunk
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

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading stream: %w", err)
	}

	return &GenerationResult{
		Content:      fullContent.String(),
		Model:        model,
		Duration:     time.Since(startTime),
		Tokens:       totalPromptTokens + totalCompletionTokens,
		PromptTokens: totalPromptTokens,
		CompletionTokens: totalCompletionTokens,
	}, nil
}

// OpenAIChatStreamResponse represents a streaming chunk response
type OpenAIChatStreamResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role    string `json:"role,omitempty"`
			Content string `json:"content,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}
