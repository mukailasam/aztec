// Package retry provides retry utilities with exponential backoff and rate limit handling.
// Inspired by qwen-code's retry pattern, it provides robust retry logic for API calls.
package retry

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	aztecerrors "github.com/user/aztec/internal/errors"
)

// RetryConfig configures retry behavior
type RetryConfig struct {
	MaxAttempts      int           // Maximum number of retry attempts
	InitialDelay     time.Duration // Initial delay between retries
	MaxDelay         time.Duration // Maximum delay cap
	Multiplier       float64       // Delay multiplier for exponential backoff
	Jitter           float64       // Random jitter factor (0.0 to 1.0)
	ShouldRetry      func(error) bool // Custom retry predicate
	OnRetry          func(int, error, time.Duration) // Callback on each retry
}

// DefaultRetryConfig returns a sensible default configuration
func DefaultRetryConfig() *RetryConfig {
	return &RetryConfig{
		MaxAttempts:  5,
		InitialDelay: 1 * time.Second,
		MaxDelay:     60 * time.Second,
		Multiplier:   2.0,
		Jitter:       0.1, // 10% jitter
	}
}

// RetryWithBackoff executes a function with exponential backoff retry logic.
// Returns the result on success or the last error after all attempts exhausted.
func RetryWithBackoff[T any](ctx context.Context, config *RetryConfig, fn func() (T, error)) (T, error) {
	if config == nil {
		config = DefaultRetryConfig()
	}

	var lastResult T
	var lastError error
	delay := config.InitialDelay

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		// Check context cancellation
		select {
		case <-ctx.Done():
			return lastResult, ctx.Err()
		default:
		}

		// Execute the function
		result, err := fn()
		if err == nil {
			return result, nil
		}

		lastResult = result
		lastError = err

		// Check if we should retry
		shouldRetry := shouldRetryError(err)
		if config.ShouldRetry != nil {
			shouldRetry = config.ShouldRetry(err)
		}

		// Don't retry if predicate says no or we're at max attempts
		if !shouldRetry || attempt == config.MaxAttempts {
			return lastResult, err
		}

		// Calculate delay with exponential backoff and jitter
		calculatedDelay := calculateDelay(delay, attempt, config)

		// Call retry callback if provided
		if config.OnRetry != nil {
			config.OnRetry(attempt, err, calculatedDelay)
		}

		// Wait before next attempt
		select {
		case <-ctx.Done():
			return lastResult, ctx.Err()
		case <-time.After(calculatedDelay):
		}

		// Increase delay for next iteration
		delay = time.Duration(float64(delay) * config.Multiplier)
		if delay > config.MaxDelay {
			delay = config.MaxDelay
		}
	}

	return lastResult, lastError
}

// calculateDelay computes the delay with exponential backoff and jitter
func calculateDelay(baseDelay time.Duration, attempt int, config *RetryConfig) time.Duration {
	// Exponential backoff: delay * multiplier^(attempt-1)
	expDelay := float64(baseDelay) * math.Pow(config.Multiplier, float64(attempt-1))
	
	// Cap at max delay
	if expDelay > float64(config.MaxDelay) {
		expDelay = float64(config.MaxDelay)
	}

	// Add jitter: random value between (delay - jitter*delay) and (delay + jitter*delay)
	if config.Jitter > 0 {
		jitterRange := expDelay * config.Jitter
		jitter := (rand.Float64() * 2 * jitterRange) - jitterRange
		expDelay += jitter
	}

	// Ensure positive delay
	if expDelay < 0 {
		expDelay = float64(baseDelay)
	}

	return time.Duration(expDelay)
}

// shouldRetryError determines if an error is retryable
func shouldRetryError(err error) bool {
	if err == nil {
		return false
	}

	// Check for context errors (not retryable)
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	// Check for AztecError retryable flag
	var aztecErr aztecerrors.AztecError
	if errors.As(err, &aztecErr) {
		return aztecErr.IsRetryable()
	}

	// Check for APIError with retryable status
	var apiErr *aztecerrors.APIError
	if errors.As(err, &apiErr) {
		return apiErr.IsRetryable()
	}

	// Check for NetworkError (usually retryable)
	var netErr *aztecerrors.NetworkError
	if errors.As(err, &netErr) {
		return true
	}

	// Check for TimeoutError (retryable)
	var timeoutErr *aztecerrors.TimeoutError
	if errors.As(err, &timeoutErr) {
		return true
	}

	// Default: not retryable
	return false
}

// RetryInfo contains information about a retryable operation
type RetryInfo struct {
	RetryAfter     time.Duration // Suggested wait time
	Reason         string        // Reason for retry (rate_limit, server_error, etc.)
	MaxRetries     int           // Maximum retries suggested
	ShouldBackoff  bool          // Whether to use exponential backoff
}

// ExtractRetryInfo extracts retry information from an error
func ExtractRetryInfo(err error) *RetryInfo {
	if err == nil {
		return nil
	}

	// Check for APIError with RetryAfter
	var apiErr *aztecerrors.APIError
	if errors.As(err, &apiErr) {
		info := &RetryInfo{
			RetryAfter:    apiErr.RetryAfter,
			ShouldBackoff: true,
		}

		switch apiErr.ErrorType {
		case "rate_limit":
			info.Reason = "rate_limit"
			info.MaxRetries = 3
		case "server_error":
			info.Reason = "server_error"
			info.MaxRetries = 5
		case "quota_exceeded":
			info.Reason = "quota_exceeded"
			info.RetryAfter = 5 * time.Minute
			info.MaxRetries = 2
		default:
			info.Reason = "unknown"
			info.MaxRetries = 3
		}

		return info
	}

	// Check for TimeoutError
	var timeoutErr *aztecerrors.TimeoutError
	if errors.As(err, &timeoutErr) {
		return &RetryInfo{
			RetryAfter:    timeoutErr.Duration / 2, // Wait half the timeout duration
			Reason:        "timeout",
			MaxRetries:    3,
			ShouldBackoff: true,
		}
	}

	// Check for NetworkError
	var netErr *aztecerrors.NetworkError
	if errors.As(err, &netErr) {
		return &RetryInfo{
			RetryAfter:    2 * time.Second,
			Reason:        "network_error",
			MaxRetries:    5,
			ShouldBackoff: true,
		}
	}

	return nil
}

// RateLimitError represents a rate limit error with retry information
type RateLimitError struct {
	Message    string
	RetryAfter time.Duration
	ResetTime  time.Time
	Limit      int
	Remaining  int
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("Rate limit exceeded. Retry after %v", e.RetryAfter)
}

// CircuitBreaker implements a simple circuit breaker pattern
type CircuitBreaker struct {
	maxFailures  int
	resetTimeout time.Duration
	failures     int
	lastFailure  time.Time
	state        CircuitState
	mu           sync.Mutex
}

type CircuitState int

const (
	CircuitClosed CircuitState = iota
	CircuitOpen
	CircuitHalfOpen
)

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(maxFailures int, resetTimeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		maxFailures:  maxFailures,
		resetTimeout: resetTimeout,
		state:        CircuitClosed,
	}
}

// Execute runs a function through the circuit breaker
func (cb *CircuitBreaker) Execute(fn func() error) error {
	cb.mu.Lock()
	
	// Check if circuit should reset
	if cb.state == CircuitOpen && time.Since(cb.lastFailure) > cb.resetTimeout {
		cb.state = CircuitHalfOpen
		cb.failures = 0
	}
	
	// Check if circuit is open
	if cb.state == CircuitOpen {
		cb.mu.Unlock()
		return fmt.Errorf("circuit breaker is open")
	}
	
	cb.mu.Unlock()
	
	// Execute the function
	err := fn()
	
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	if err != nil {
		cb.failures++
		cb.lastFailure = time.Now()
		
		if cb.failures >= cb.maxFailures {
			cb.state = CircuitOpen
		}
		
		return err
	}
	
	// Success - reset if in half-open state
	if cb.state == CircuitHalfOpen {
		cb.state = CircuitClosed
		cb.failures = 0
	}
	
	return nil
}

// GetState returns the current circuit state
func (cb *CircuitBreaker) GetState() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// Reset manually resets the circuit breaker
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.state = CircuitClosed
	cb.failures = 0
}

// WithRetry wraps a function with retry logic using default config
func WithRetry[T any](ctx context.Context, fn func() (T, error)) (T, error) {
	return RetryWithBackoff(ctx, nil, fn)
}

// RetryableFunc is a function that can be retried
type RetryableFunc[T any] func() (T, error)

// Builder provides a fluent interface for configuring retries
type Builder[T any] struct {
	config *RetryConfig
	fn     RetryableFunc[T]
}

// NewBuilder creates a new retry builder
func NewBuilder[T any](fn RetryableFunc[T]) *Builder[T] {
	return &Builder[T]{
		config: DefaultRetryConfig(),
		fn:     fn,
	}
}

// MaxAttempts sets the maximum number of attempts
func (b *Builder[T]) MaxAttempts(attempts int) *Builder[T] {
	b.config.MaxAttempts = attempts
	return b
}

// InitialDelay sets the initial delay
func (b *Builder[T]) InitialDelay(delay time.Duration) *Builder[T] {
	b.config.InitialDelay = delay
	return b
}

// MaxDelay sets the maximum delay
func (b *Builder[T]) MaxDelay(delay time.Duration) *Builder[T] {
	b.config.MaxDelay = delay
	return b
}

// Multiplier sets the exponential backoff multiplier
func (b *Builder[T]) Multiplier(multiplier float64) *Builder[T] {
	b.config.Multiplier = multiplier
	return b
}

// Jitter sets the jitter factor
func (b *Builder[T]) Jitter(jitter float64) *Builder[T] {
	b.config.Jitter = jitter
	return b
}

// OnRetry sets the retry callback
func (b *Builder[T]) OnRetry(callback func(int, error, time.Duration)) *Builder[T] {
	b.config.OnRetry = callback
	return b
}

// ShouldRetry sets the custom retry predicate
func (b *Builder[T]) ShouldRetry(predicate func(error) bool) *Builder[T] {
	b.config.ShouldRetry = predicate
	return b
}

// Execute runs the function with the configured retry logic
func (b *Builder[T]) Execute(ctx context.Context) (T, error) {
	return RetryWithBackoff(ctx, b.config, b.fn)
}
