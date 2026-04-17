// Package errors provides a comprehensive error handling system for Aztec.
// Inspired by qwen-code's error hierarchy, it provides typed errors with
// exit codes, retry information, and user-friendly messages.
package errors

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// ErrorCode represents standardized exit codes
type ErrorCode int

const (
	ExitSuccess           ErrorCode = 0
	ExitGeneralError      ErrorCode = 1
	ExitConfigError       ErrorCode = 2
	ExitNetworkError      ErrorCode = 3
	ExitAuthError         ErrorCode = 4
	ExitRateLimit         ErrorCode = 5
	ExitQuotaExceeded     ErrorCode = 6
	ExitTimeout           ErrorCode = 7
	ExitFileError         ErrorCode = 8
	ExitPermissionDenied  ErrorCode = 9
	ExitInvalidInput      ErrorCode = 10
	ExitToolError         ErrorCode = 11
	ExitProviderError     ErrorCode = 12
	ExitSessionError      ErrorCode = 13
)

// AztecError is the base error type for all Aztec errors
type AztecError interface {
	error
	Code() ErrorCode
	IsRetryable() bool
	IsFatal() bool
	Unwrap() error
}

// BaseError provides common error functionality
type BaseError struct {
	Message   string
	ErrorCode      ErrorCode
	Retryable bool
	Fatal     bool
	Cause     error
}

func (e *BaseError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *BaseError) Code() ErrorCode {
	return e.ErrorCode
}

func (e *BaseError) IsRetryable() bool {
	return e.Retryable
}

func (e *BaseError) IsFatal() bool {
	return e.Fatal
}

func (e *BaseError) Unwrap() error {
	return e.Cause
}

// FatalError represents a critical error that should terminate the application
type FatalError struct {
	*BaseError
}

func NewFatalError(message string, code ErrorCode) *FatalError {
	return &FatalError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    code,
			Fatal:   true,
		},
	}
}

func NewFatalErrorWithCause(message string, code ErrorCode, cause error) *FatalError {
	return &FatalError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    code,
			Fatal:   true,
			Cause:   cause,
		},
	}
}

// ConfigError represents configuration-related errors
type ConfigError struct {
	*BaseError
	Field string
}

func NewConfigError(field, message string) *ConfigError {
	return &ConfigError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitConfigError,
			Fatal:   true,
		},
		Field: field,
	}
}

func NewConfigErrorWithCause(field, message string, cause error) *ConfigError {
	return &ConfigError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitConfigError,
			Fatal:   true,
			Cause:   cause,
		},
		Field: field,
	}
}

// NetworkError represents network connectivity issues
type NetworkError struct {
	*BaseError
	URL    string
	Method string
}

func NewNetworkError(url, method, message string) *NetworkError {
	return &NetworkError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitNetworkError,
			Retryable: true,
		},
		URL:    url,
		Method: method,
	}
}

func NewNetworkErrorWithCause(url, method, message string, cause error) *NetworkError {
	return &NetworkError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitNetworkError,
			Retryable: true,
			Cause:   cause,
		},
		URL:    url,
		Method: method,
	}
}

// APIError represents errors from model provider APIs
type APIError struct {
	*BaseError
	Provider   string
	StatusCode int
	ErrorType  string
	RetryAfter time.Duration
}

func NewAPIError(provider, message string, statusCode int) *APIError {
	err := &APIError{
		BaseError: &BaseError{
			Message:   message,
			ErrorCode:      ExitProviderError,
			Retryable: isRetryableStatus(statusCode),
		},
		Provider:   provider,
		StatusCode: statusCode,
	}
	
	if statusCode == 429 {
		err.ErrorType = "rate_limit"
		err.ErrorCode = ExitRateLimit
		err.RetryAfter = 60 * time.Second
	} else if statusCode >= 500 {
		err.ErrorType = "server_error"
		err.Retryable = true
	}
	
	return err
}

func NewAPIErrorWithRetry(provider, message string, statusCode int, retryAfter time.Duration) *APIError {
	return &APIError{
		BaseError: &BaseError{
			Message:   message,
			ErrorCode:      ExitRateLimit,
			Retryable: true,
		},
		Provider:   provider,
		StatusCode: statusCode,
		ErrorType:  "rate_limit",
		RetryAfter: retryAfter,
	}
}

func isRetryableStatus(statusCode int) bool {
	return statusCode == 429 || statusCode >= 500
}

// TimeoutError represents operation timeout
type TimeoutError struct {
	*BaseError
	Operation string
	Duration  time.Duration
}

func NewTimeoutError(operation string, duration time.Duration) *TimeoutError {
	return &TimeoutError{
		BaseError: &BaseError{
			Message:   fmt.Sprintf("Operation '%s' timed out after %v", operation, duration),
			ErrorCode:      ExitTimeout,
			Retryable: true,
		},
		Operation: operation,
		Duration:  duration,
	}
}

// FileError represents file system operation errors
type FileError struct {
	*BaseError
	Path       string
	Operation  string
}

func NewFileError(path, operation, message string) *FileError {
	return &FileError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitFileError,
		},
		Path:      path,
		Operation: operation,
	}
}

func NewFileNotFoundError(path string) *FileError {
	return &FileError{
		BaseError: &BaseError{
			Message: fmt.Sprintf("File not found: %s", path),
			ErrorCode:    ExitFileError,
		},
		Path:      path,
		Operation: "read",
	}
}

// PermissionError represents permission denied errors
type PermissionError struct {
	*BaseError
	Path      string
	Operation string
}

func NewPermissionError(path, operation string) *PermissionError {
	return &PermissionError{
		BaseError: &BaseError{
			Message: fmt.Sprintf("Permission denied: %s", operation),
			ErrorCode:    ExitPermissionDenied,
			Fatal:   true,
		},
		Path:      path,
		Operation: operation,
	}
}

// ToolError represents tool execution errors
type ToolError struct {
	*BaseError
	ToolName string
	Command  string
	Output   string
}

func NewToolError(toolName, command, message string) *ToolError {
	return &ToolError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitToolError,
		},
		ToolName: toolName,
		Command:  command,
	}
}

func NewToolErrorWithOutput(toolName, command, message, output string) *ToolError {
	return &ToolError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitToolError,
		},
		ToolName: toolName,
		Command:  command,
		Output:   output,
	}
}

// SessionError represents session management errors
type SessionError struct {
	*BaseError
	SessionID string
}

func NewSessionError(sessionID, message string) *SessionError {
	return &SessionError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitSessionError,
		},
		SessionID: sessionID,
	}
}

// InputError represents invalid user input
type InputError struct {
	*BaseError
	Input string
}

func NewInputError(input, message string) *InputError {
	return &InputError{
		BaseError: &BaseError{
			Message: message,
			ErrorCode:    ExitInvalidInput,
			Fatal:   true,
		},
		Input: input,
	}
}

// FormatErrorMessage formats an error for user display
func FormatErrorMessage(err error, verbose bool) string {
	if err == nil {
		return ""
	}

	var sb strings.Builder
	
	switch e := err.(type) {
	case *APIError:
		sb.WriteString(formatAPIError(e))
	case *NetworkError:
		sb.WriteString(formatNetworkError(e))
	case *TimeoutError:
		sb.WriteString(formatTimeoutError(e))
	case *FileError:
		sb.WriteString(formatFileError(e))
	case *PermissionError:
		sb.WriteString(formatPermissionError(e))
	case *ToolError:
		sb.WriteString(formatToolError(e))
	case *ConfigError:
		sb.WriteString(formatConfigError(e))
	case *FatalError:
		sb.WriteString(formatFatalError(e))
	default:
		if verbose {
			sb.WriteString(fmt.Sprintf("Error: %v", err))
		} else {
			sb.WriteString(fmt.Sprintf("Error: %v", err))
		}
	}
	
	return sb.String()
}

func formatAPIError(e *APIError) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("API Error from %s", e.Provider))
	
	if e.ErrorType == "rate_limit" {
		sb.WriteString(fmt.Sprintf(": Rate limit exceeded. Please wait %v before retrying.", e.RetryAfter))
	} else if e.StatusCode > 0 {
		sb.WriteString(fmt.Sprintf(" (HTTP %d): %s", e.StatusCode, e.Message))
	} else {
		sb.WriteString(fmt.Sprintf(": %s", e.Message))
	}
	
	return sb.String()
}

func formatNetworkError(e *NetworkError) string {
	return fmt.Sprintf("Network error: Failed to connect to %s (%s). Please check your connection.", e.URL, e.Method)
}

func formatTimeoutError(e *TimeoutError) string {
	return fmt.Sprintf("Timeout: %s took too long (%v). Consider increasing the timeout or retrying.", e.Operation, e.Duration)
}

func formatFileError(e *FileError) string {
	return fmt.Sprintf("File error: %s - %s (%s)", e.Operation, e.Path, e.Message)
}

func formatPermissionError(e *PermissionError) string {
	return fmt.Sprintf("Permission denied: Cannot %s %s. Please check file permissions.", e.Operation, e.Path)
}

func formatToolError(e *ToolError) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Tool error: %s failed", e.ToolName))
	
	if e.Command != "" {
		sb.WriteString(fmt.Sprintf(" (command: %s)", e.Command))
	}
	
	sb.WriteString(fmt.Sprintf(": %s", e.Message))
	
	if e.Output != "" && len(e.Output) < 200 {
		sb.WriteString(fmt.Sprintf("\nOutput: %s", e.Output))
	}
	
	return sb.String()
}

func formatConfigError(e *ConfigError) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Configuration error"))
	
	if e.Field != "" {
		sb.WriteString(fmt.Sprintf(" in '%s'", e.Field))
	}
	
	sb.WriteString(fmt.Sprintf(": %s", e.Message))
	
	return sb.String()
}

func formatFatalError(e *FatalError) string {
	return fmt.Sprintf("Fatal error: %s", e.Message)
}

// GetExitCode returns the appropriate exit code for an error
func GetExitCode(err error) int {
	if err == nil {
		return int(ExitSuccess)
	}
	
	if aztecErr, ok := err.(AztecError); ok {
		return int(aztecErr.Code())
	}
	
	return int(ExitGeneralError)
}

// IsRetryable checks if an error is retryable
func IsRetryable(err error) bool {
	if aztecErr, ok := err.(AztecError); ok {
		return aztecErr.IsRetryable()
	}
	return false
}

// IsFatal checks if an error is fatal (should terminate)
func IsFatal(err error) bool {
	if aztecErr, ok := err.(AztecError); ok {
		return aztecErr.IsFatal()
	}
	return false
}

// WrapError wraps an existing error with additional context
func WrapError(err error, message string) error {
	if err == nil {
		return nil
	}
	
	if aztecErr, ok := err.(AztecError); ok {
		return &BaseError{
			Message:   message,
			ErrorCode:      aztecErr.Code(),
			Retryable: aztecErr.IsRetryable(),
			Fatal:     aztecErr.IsFatal(),
			Cause:     err,
		}
	}
	
	return &BaseError{
		Message: message,
		ErrorCode:    ExitGeneralError,
		Cause:   err,
	}
}

// HandleCriticalError handles critical errors by logging and exiting
func HandleCriticalError(err error) {
	if err == nil {
		return
	}
	
	formatted := FormatErrorMessage(err, true)
	fmt.Fprintln(os.Stderr, formatted)
	
	exitCode := GetExitCode(err)
	os.Exit(exitCode)
}
