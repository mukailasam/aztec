// Package stream provides streaming output management for tool execution.
package stream

import (
	"fmt"
	"math"
	"strings"
)

// Binary detection constants
const (
	binaryCheckSize   = 8192  // Check first 8KB
	nullByteThreshold = 0.01  // 1% null bytes = binary
	nonPrintThreshold = 0.10  // 10% non-printable = binary
)

// IsBinaryOutput detects if data is binary
func IsBinaryOutput(data []byte) bool {
	if len(data) == 0 {
		return false
	}

	// Check first N bytes for null bytes and non-printable chars
	checkLen := binaryCheckSize
	if len(data) < checkLen {
		checkLen = len(data)
	}

	nullCount := 0
	nonPrintable := 0

	for _, b := range data[:checkLen] {
		if b == 0 {
			nullCount++
		}
		// Check for non-printable (excluding common whitespace)
		if b < 32 && b != '\n' && b != '\r' && b != '\t' {
			nonPrintable++
		}
	}

	// More than 1% null bytes = binary
	if float64(nullCount)/float64(checkLen) > nullByteThreshold {
		return true
	}

	// More than 10% non-printable = binary
	if float64(nonPrintable)/float64(checkLen) > nonPrintThreshold {
		return true
	}

	return false
}

// IsBinaryString checks if a string contains binary data
func IsBinaryString(s string) bool {
	return IsBinaryOutput([]byte(s))
}

// SafeString returns a safe-to-display string, replacing binary with placeholder
func SafeString(data []byte) string {
	if IsBinaryOutput(data) {
		return "[Binary output - " + FormatSize(len(data)) + "]"
	}
	return string(data)
}

// FormatSize formats a byte count as human-readable
func FormatSize(bytes int) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.2f GB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.2f MB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.2f KB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%d bytes", bytes)
	}
}

// TruncationConfig configures output truncation
type TruncationConfig struct {
	MaxLines       int    // Maximum lines before truncation
	MaxBytes       int    // Maximum bytes before truncation
	KeepStart      int    // Lines to keep at start
	KeepEnd        int    // Lines to keep at end
	CollapseMarker string // Marker to show for collapsed content
}

// DefaultTruncationConfig returns default truncation settings
func DefaultTruncationConfig() TruncationConfig {
	return TruncationConfig{
		MaxLines:       500,
		MaxBytes:       100 * 1024, // 100KB
		KeepStart:      200,
		KeepEnd:        50,
		CollapseMarker: "... [%d lines collapsed] ...",
	}
}

// TruncateOutput truncates long output while keeping start and end
func TruncateOutput(output string, config TruncationConfig) string {
	// Check byte limit first
	if len(output) > config.MaxBytes {
		keepStart := config.MaxBytes / 2
		keepEnd := keepStart
		if keepStart > len(output) {
			keepStart = len(output)
		}
		if keepEnd > len(output)-keepStart {
			keepEnd = len(output) - keepStart
		}
		
		collapsed := len(output) - keepStart - keepEnd
		return output[:keepStart] + 
			fmt.Sprintf("\n\n... [%s collapsed] ...\n\n", FormatSize(collapsed)) + 
			output[len(output)-keepEnd:]
	}

	// Check line limit
	lines := strings.Split(output, "\n")
	if len(lines) <= config.MaxLines {
		return output
	}

	keepStart := config.KeepStart
	keepEnd := config.KeepEnd
	
	// Ensure we don't overlap
	if keepStart+keepEnd > len(lines) {
		keepStart = len(lines) / 2
		keepEnd = len(lines) - keepStart
	}

	collapsed := len(lines) - keepStart - keepEnd

	var sb strings.Builder
	
	// Add start lines
	for i := 0; i < keepStart; i++ {
		sb.WriteString(lines[i])
		sb.WriteString("\n")
	}

	// Add collapse marker
	sb.WriteString(fmt.Sprintf("\n%s\n\n", fmt.Sprintf(config.CollapseMarker, collapsed)))

	// Add end lines
	for i := len(lines) - keepEnd; i < len(lines); i++ {
		sb.WriteString(lines[i])
		sb.WriteString("\n")
	}

	return sb.String()
}

// SmartTruncate applies both binary detection and truncation
func SmartTruncate(output string) string {
	// First check if binary
	if IsBinaryString(output) {
		return SafeString([]byte(output))
	}

	// Then apply truncation
	config := DefaultTruncationConfig()
	return TruncateOutput(output, config)
}

// FormatOutput formats output for display with proper handling
func FormatOutput(output string, verbose bool) string {
	if !verbose {
		return SmartTruncate(output)
	}
	
	// In verbose mode, still check for binary
	if IsBinaryString(output) {
		return SafeString([]byte(output))
	}
	
	return output
}

// CountLines counts the number of lines in output
func CountLines(output string) int {
	if output == "" {
		return 0
	}
	return strings.Count(output, "\n") + 1
}

// GetOutputStats returns statistics about output
type OutputStats struct {
	Bytes     int     `json:"bytes"`
	Lines     int     `json:"lines"`
	IsBinary  bool    `json:"is_binary"`
	Truncated bool    `json:"truncated"`
}

// GetOutputStats returns statistics about output
func GetOutputStats(output string) OutputStats {
	config := DefaultTruncationConfig()
	
	return OutputStats{
		Bytes:     len(output),
		Lines:     CountLines(output),
		IsBinary:  IsBinaryString(output),
		Truncated: len(output) > config.MaxBytes || CountLines(output) > config.MaxLines,
	}
}

// Clamp ensures a value is within a range
func Clamp(value, min, max int) int {
	return int(math.Max(float64(min), math.Min(float64(max), float64(value))))
}
