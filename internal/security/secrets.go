// Package security provides secret detection and redaction capabilities.
package security

import (
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// SecretType represents the type of detected secret
type SecretType string

const (
	SecretAWSAccessKey     SecretType = "aws_access_key"
	SecretAWSSecretKey     SecretType = "aws_secret_key"
	SecretGitHubToken      SecretType = "github_token"
	SecretOpenAIKey        SecretType = "openai_key"
	SecretGoogleAPIKey     SecretType = "google_api_key"
	SecretStripeKey        SecretType = "stripe_key"
	SecretSlackToken       SecretType = "slack_token"
	SecretTwilioKey        SecretType = "twilio_key"
	SecretSendGridKey      SecretType = "sendgrid_key"
	SecretHerokuAPIKey     SecretType = "heroku_api_key"
	SecretNPMToken         SecretType = "npm_token"
	SecretPyPIPassword     SecretType = "pypi_password"
	SecretDockerPassword   SecretType = "docker_password"
	SecretSSHPrivateKey    SecretType = "ssh_private_key"
	SecretJWT              SecretType = "jwt"
	SecretBase64Encoded    SecretType = "base64_encoded"
	SecretGenericAPIKey    SecretType = "generic_api_key"
	SecretPassword         SecretType = "password"
)

// SecretMatch represents a detected secret
type SecretMatch struct {
	Type       SecretType `json:"type"`
	Pattern    string     `json:"pattern"`
	Value      string     `json:"value"`
	Redacted   string     `json:"redacted"`
	StartPosition int     `json:"start_position"`
	EndPosition   int     `json:"end_position"`
	Confidence float64   `json:"confidence"` // 0.0 - 1.0
	Context    string     `json:"context"`    // Surrounding context
}

// DetectionResult is the result of scanning content
type DetectionResult struct {
	Content      string        `json:"content"`
	HasSecrets   bool          `json:"has_secrets"`
	Secrets      []SecretMatch `json:"secrets"`
	RedactedContent string     `json:"redacted_content"`
}

// secretPattern defines a regex pattern for detecting secrets
type secretPattern struct {
	Type       SecretType
	Pattern    *regexp.Regexp
	Confidence float64
	GroupName  string
}

// patterns is the list of secret detection patterns
var patterns = []secretPattern{
	{
		Type:       SecretAWSAccessKey,
		Pattern:    regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		Confidence: 0.95,
		GroupName:  "AWS Access Key ID",
	},
	{
		Type:       SecretAWSSecretKey,
		Pattern:    regexp.MustCompile(`(?i)(aws[_-]?secret[_-]?access[_-]?key|aws[_-]?secret)\s*[=:]\s*['"]?([A-Za-z0-9/+=]{40})['"]?`),
		Confidence: 0.90,
		GroupName:  "AWS Secret Access Key",
	},
	{
		Type:       SecretGitHubToken,
		Pattern:    regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]{36,}`),
		Confidence: 0.95,
		GroupName:  "GitHub Token",
	},
	{
		Type:       SecretOpenAIKey,
		Pattern:    regexp.MustCompile(`sk-[A-Za-z0-9]{48}`),
		Confidence: 0.95,
		GroupName:  "OpenAI API Key",
	},
	{
		Type:       SecretGoogleAPIKey,
		Pattern:    regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`),
		Confidence: 0.90,
		GroupName:  "Google API Key",
	},
	{
		Type:       SecretStripeKey,
		Pattern:    regexp.MustCompile(`(?:sk|pk)_(?:test|live)_[0-9a-zA-Z]{24,}`),
		Confidence: 0.95,
		GroupName:  "Stripe API Key",
	},
	{
		Type:       SecretSlackToken,
		Pattern:    regexp.MustCompile(`xox[baprs]-[0-9]{10,13}-[0-9]{10,13}-[a-zA-Z0-9]{24}`),
		Confidence: 0.95,
		GroupName:  "Slack Token",
	},
	{
		Type:       SecretTwilioKey,
		Pattern:    regexp.MustCompile(`SK[0-9a-fA-F]{32}`),
		Confidence: 0.85,
		GroupName:  "Twilio API Key",
	},
	{
		Type:       SecretSendGridKey,
		Pattern:    regexp.MustCompile(`SG\.[a-zA-Z0-9_-]{22}\.[a-zA-Z0-9_-]{43}`),
		Confidence: 0.95,
		GroupName:  "SendGrid API Key",
	},
	{
		Type:       SecretHerokuAPIKey,
		Pattern:    regexp.MustCompile(`(?i)heroku[_-]?api[_-]?key\s*[=:]\s*['"]?[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}['"]?`),
		Confidence: 0.85,
		GroupName:  "Heroku API Key",
	},
	{
		Type:       SecretNPMToken,
		Pattern:    regexp.MustCompile(`//registry\.npmjs\.org/:_authToken=\s*[a-zA-Z0-9_-]+`),
		Confidence: 0.90,
		GroupName:  "NPM Token",
	},
	{
		Type:       SecretPyPIPassword,
		Pattern:    regexp.MustCompile(`pypi-[A-Za-z0-9_-]{50,}`),
		Confidence: 0.90,
		GroupName:  "PyPI API Token",
	},
	{
		Type:       SecretSSHPrivateKey,
		Pattern:    regexp.MustCompile(`-----BEGIN (?:RSA |EC |DSA |OPENSSH )?PRIVATE KEY-----`),
		Confidence: 0.99,
		GroupName:  "SSH Private Key",
	},
	{
		Type:       SecretJWT,
		Pattern:    regexp.MustCompile(`eyJ[A-Za-z0-9_-]*\.eyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]*`),
		Confidence: 0.85,
		GroupName:  "JWT Token",
	},
	{
		Type:       SecretGenericAPIKey,
		Pattern:    regexp.MustCompile(`(?i)(api[_-]?key|apikey|api[_-]?secret|access[_-]?token)\s*[=:]\s*['"]?[A-Za-z0-9_-]{20,}['"]?`),
		Confidence: 0.70,
		GroupName:  "Generic API Key",
	},
	{
		Type:       SecretPassword,
		Pattern:    regexp.MustCompile(`(?i)(password|passwd|pwd|secret)\s*[=:]\s*['"]?[^\s'"]{8,}['"]?`),
		Confidence: 0.65,
		GroupName:  "Password",
	},
}

// DetectSecrets scans content for secrets
func DetectSecrets(content string) *DetectionResult {
	result := &DetectionResult{
		Content: content,
		Secrets: make([]SecretMatch, 0),
	}

	// Check each pattern
	for _, sp := range patterns {
		matches := sp.Pattern.FindAllStringSubmatchIndex(content, -1)
		for _, match := range matches {
			secret := extractMatch(content, match, sp)
			if secret.Confidence >= 0.6 { // Minimum confidence threshold
				result.Secrets = append(result.Secrets, secret)
			}
		}
	}

	// Sort by confidence (highest first)
	sortSecretsByConfidence(result.Secrets)

	result.HasSecrets = len(result.Secrets) > 0

	// Generate redacted content
	if result.HasSecrets {
		result.RedactedContent = redactSecrets(content, result.Secrets)
	} else {
		result.RedactedContent = content
	}

	return result
}

// RedactSecrets redacts secrets from content
func RedactSecrets(content string) string {
	result := DetectSecrets(content)
	return result.RedactedContent
}

// HasSecrets checks if content contains secrets
func HasSecrets(content string) bool {
	return DetectSecrets(content).HasSecrets
}

// GetSecretSummary returns a summary of detected secrets
func GetSecretSummary(content string) string {
	result := DetectSecrets(content)
	if !result.HasSecrets {
		return "✅ No secrets detected"
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("⚠️ Detected %d secret(s):\n\n", len(result.Secrets)))

	for _, secret := range result.Secrets {
		sb.WriteString(fmt.Sprintf("- %s (%.0f%% confidence)\n", 
			secret.Type, secret.Confidence*100))
	}

	return sb.String()
}

// ValidateNoSecrets validates that content has no secrets
func ValidateNoSecrets(content string) error {
	result := DetectSecrets(content)
	if result.HasSecrets {
		return fmt.Errorf("detected %d secret(s) in content", len(result.Secrets))
	}
	return nil
}

// Helper functions

func extractMatch(content string, match []int, sp secretPattern) SecretMatch {
	// Get the full match
	start, end := match[0], match[1]
	value := content[start:end]

	// If there's a capture group, use that for the actual secret
	if len(match) > 2 {
		value = content[match[2]:match[3]]
	}

	// Get context (surrounding text)
	contextStart := max(0, start-50)
	contextEnd := min(len(content), end+50)
	context := content[contextStart:contextEnd]
	if contextStart > 0 {
		context = "..." + context
	}
	if contextEnd < len(content) {
		context = context + "..."
	}

	// Create redacted version
	redacted := redactValue(value)

	return SecretMatch{
		Type:        sp.Type,
		Pattern:     sp.Pattern.String(),
		Value:       value,
		Redacted:    redacted,
		StartPosition: start,
		EndPosition:   end,
		Confidence:  sp.Confidence,
		Context:     context,
	}
}

func redactValue(value string) string {
	if len(value) <= 8 {
		return "[REDACTED]"
	}

	// Show first 4 and last 4 characters
	prefix := value[:4]
	suffix := value[len(value)-4:]
	return fmt.Sprintf("%s...%s", prefix, suffix)
}

func redactSecrets(content string, secrets []SecretMatch) string {
	result := content
	for _, secret := range secrets {
		result = strings.ReplaceAll(result, secret.Value, "[REDACTED:"+string(secret.Type)+"]")
	}
	return result
}

func sortSecretsByConfidence(secrets []SecretMatch) {
	// Simple bubble sort
	for i := 0; i < len(secrets)-1; i++ {
		for j := 0; j < len(secrets)-i-1; j++ {
			if secrets[j].Confidence < secrets[j+1].Confidence {
				secrets[j], secrets[j+1] = secrets[j+1], secrets[j]
			}
		}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// IsBase64Encoded checks if a string looks like base64-encoded data
func IsBase64Encoded(s string) bool {
	// Check if it looks like base64
	if len(s) < 20 {
		return false
	}

	// Try to decode
	_, err := base64.StdEncoding.DecodeString(s)
	return err == nil
}

// DecodeBase64Secrets finds and decodes base64-encoded secrets
func DecodeBase64Secrets(content string) []string {
	var decoded []string

	// Find potential base64 strings
	base64Pattern := regexp.MustCompile(`[A-Za-z0-9+/]{40,}={0,2}`)
	matches := base64Pattern.FindAllString(content, -1)

	for _, match := range matches {
		decoded_bytes, err := base64.StdEncoding.DecodeString(match)
		if err == nil {
			decoded_str := string(decoded_bytes)
			// Check if decoded content looks like a secret
			if HasSecrets(decoded_str) {
				decoded = append(decoded, decoded_str)
			}
		}
	}

	return decoded
}

// GetSecretTypeCount returns count of each secret type
func GetSecretTypeCount(content string) map[SecretType]int {
	result := DetectSecrets(content)
	counts := make(map[SecretType]int)

	for _, secret := range result.Secrets {
		counts[secret.Type]++
	}

	return counts
}

// FormatSecretForDisplay formats a secret match for safe display
func FormatSecretForDisplay(secret SecretMatch) string {
	return fmt.Sprintf("[%s: %s]", secret.Type, secret.Redacted)
}

// ScanFile scans a file for secrets
func ScanFile(path string) (*DetectionResult, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return DetectSecrets(string(content)), nil
}
