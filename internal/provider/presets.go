package provider

// ProviderPresets returns common provider configurations
func ProviderPresets() map[string]UniversalProviderConfig {
	return map[string]UniversalProviderConfig{
		"openai": {
			BaseURL:   "https://api.openai.com/v1",
			APIKeyEnv: "OPENAI_API_KEY",
			Model:     "gpt-4o",
		},
		"azure-openai": {
			BaseURL:   "https://{resource}.openai.azure.com/openai/deployments/{deployment}/v1",
			APIKeyEnv: "AZURE_OPENAI_API_KEY",
			Model:     "gpt-4o",
		},
		"ollama": {
			BaseURL: "http://localhost:11434/v1",
			Model:   "llama3.1:8b",
		},
		"vllm": {
			BaseURL: "http://localhost:8000/v1",
			Model:   "Qwen/Qwen2.5-Coder-32B-Instruct",
		},
		"lmstudio": {
			BaseURL: "http://localhost:1234/v1",
			Model:   "local-model",
		},
		"openrouter": {
			BaseURL:   "https://openrouter.ai/api/v1",
			APIKeyEnv: "OPENROUTER_API_KEY",
			Model:     "google/gemini-2.0-flash",
		},
		"together": {
			BaseURL:   "https://api.together.xyz/v1",
			APIKeyEnv: "TOGETHER_API_KEY",
			Model:     "meta-llama/Llama-3.3-70B-Instruct-Turbo",
		},
		"groq": {
			BaseURL:   "https://api.groq.com/openai/v1",
			APIKeyEnv: "GROQ_API_KEY",
			Model:     "llama-3.3-70b-versatile",
		},
		"deepseek": {
			BaseURL:   "https://api.deepseek.com/v1",
			APIKeyEnv: "DEEPSEEK_API_KEY",
			Model:     "deepseek-chat",
		},
		"mistral": {
			BaseURL:   "https://api.mistral.ai/v1",
			APIKeyEnv: "MISTRAL_API_KEY",
			Model:     "mistral-large-latest",
		},
	}
}

// GetProviderPreset returns a preset configuration by name
func GetProviderPreset(name string) (UniversalProviderConfig, bool) {
	presets := ProviderPresets()
	config, ok := presets[name]
	return config, ok
}
