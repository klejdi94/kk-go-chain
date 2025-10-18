package llms

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
)

type RetryConfig struct {
	MaxRetries      int           `json:"max_retries"`
	BaseDelay       time.Duration `json:"base_delay"`
	MaxDelay        time.Duration `json:"max_delay"`
	Multiplier      float64       `json:"multiplier"`
	Jitter          bool          `json:"jitter"`
	RetryableErrors []string      `json:"retryable_errors"`
}

func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries: 3,
		BaseDelay:  time.Second,
		MaxDelay:   30 * time.Second,
		Multiplier: 2.0,
		Jitter:     true,
		RetryableErrors: []string{
			"rate_limit_exceeded",
			"server_error",
			"timeout",
			"connection_error",
			"503",
			"502",
			"500",
			"429", // Too Many Requests
		},
	}
}

type RetryableError struct {
	Err           error
	RetryAfter    time.Duration
	IsRateLimited bool
	StatusCode    int
}

func (e *RetryableError) Error() string {
	return e.Err.Error()
}

func (e *RetryableError) Unwrap() error {
	return e.Err
}

func IsRetryable(err error, config RetryConfig) (*RetryableError, bool) {
	if err == nil {
		return nil, false
	}

	errStr := strings.ToLower(err.Error())

	// Check for retryable error patterns
	for _, pattern := range config.RetryableErrors {
		if strings.Contains(errStr, strings.ToLower(pattern)) {
			retryErr := &RetryableError{
				Err: err,
			}

			// Check for rate limiting
			if strings.Contains(errStr, "429") || strings.Contains(errStr, "rate_limit") {
				retryErr.IsRateLimited = true
				retryErr.StatusCode = 429

				// Try to extract retry-after header value from error message
				if retryAfter := extractRetryAfter(errStr); retryAfter > 0 {
					retryErr.RetryAfter = retryAfter
				}
			}

			// Check for server errors
			if strings.Contains(errStr, "500") || strings.Contains(errStr, "502") || strings.Contains(errStr, "503") {
				retryErr.StatusCode = 500
			}

			return retryErr, true
		}
	}

	return nil, false
}

func extractRetryAfter(errStr string) time.Duration {
	// This is a simplified implementation
	// In practice, you'd parse the actual HTTP headers
	if strings.Contains(errStr, "retry after") {
		// Try to extract seconds from common patterns
		// This would need more sophisticated parsing in production
		return 60 * time.Second // Default fallback
	}
	return 0
}

func ExponentialBackoff(attempt int, config RetryConfig) time.Duration {
	if attempt <= 0 {
		return config.BaseDelay
	}

	// Calculate exponential delay
	delay := float64(config.BaseDelay) * math.Pow(config.Multiplier, float64(attempt-1))

	// Cap at max delay
	if delay > float64(config.MaxDelay) {
		delay = float64(config.MaxDelay)
	}

	// Add jitter if enabled
	if config.Jitter {
		jitter := rand.Float64() * 0.1 * delay // 10% jitter
		delay += jitter
	}

	return time.Duration(delay)
}

func RetryWithBackoff(ctx context.Context, config RetryConfig, fn func() error) error {
	var lastErr error

	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		// Execute the function
		err := fn()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Check if this is the last attempt
		if attempt == config.MaxRetries {
			break
		}

		// Check if error is retryable
		retryErr, isRetryable := IsRetryable(err, config)
		if !isRetryable {
			return err // Non-retryable error
		}

		// Calculate delay
		var delay time.Duration
		if retryErr.IsRateLimited && retryErr.RetryAfter > 0 {
			// Use server-specified retry-after for rate limiting
			delay = retryErr.RetryAfter
		} else {
			// Use exponential backoff
			delay = ExponentialBackoff(attempt+1, config)
		}

		// Wait with context cancellation support
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			continue
		}
	}

	return fmt.Errorf("max retries (%d) exceeded, last error: %w", config.MaxRetries, lastErr)
}

type RateLimiter struct {
	tokens     chan struct{}
	refillRate time.Duration
	capacity   int
	stop       chan struct{}
}

func NewRateLimiter(requestsPerSecond int) *RateLimiter {
	capacity := requestsPerSecond
	if capacity <= 0 {
		capacity = 10 // Default
	}

	rl := &RateLimiter{
		tokens:     make(chan struct{}, capacity),
		refillRate: time.Second / time.Duration(requestsPerSecond),
		capacity:   capacity,
		stop:       make(chan struct{}),
	}

	// Fill initial tokens
	for i := 0; i < capacity; i++ {
		rl.tokens <- struct{}{}
	}

	// Start refill goroutine
	go rl.refill()

	return rl
}

func (rl *RateLimiter) Wait(ctx context.Context) error {
	select {
	case <-rl.tokens:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-rl.stop:
		return fmt.Errorf("rate limiter stopped")
	}
}

func (rl *RateLimiter) refill() {
	ticker := time.NewTicker(rl.refillRate)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			select {
			case rl.tokens <- struct{}{}:
				// Token added
			default:
				// Bucket is full
			}
		case <-rl.stop:
			return
		}
	}
}

func (rl *RateLimiter) Close() {
	close(rl.stop)
}

func WithRetry(config RetryConfig) Option {
	return func(opts *CallOptions) {
		if opts.Metadata == nil {
			opts.Metadata = make(map[string]any)
		}
		opts.Metadata["retry_config"] = config
	}
}

func WithRateLimit(requestsPerSecond int) Option {
	return func(opts *CallOptions) {
		if opts.Metadata == nil {
			opts.Metadata = make(map[string]any)
		}
		opts.Metadata["rate_limit"] = requestsPerSecond
	}
}

func GetRetryConfig(opts *CallOptions) RetryConfig {
	if opts.Metadata != nil {
		if config, exists := opts.Metadata["retry_config"]; exists {
			if retryConfig, ok := config.(RetryConfig); ok {
				return retryConfig
			}
		}
	}
	return DefaultRetryConfig()
}

func GetRateLimit(opts *CallOptions) int {
	if opts.Metadata != nil {
		if limit, exists := opts.Metadata["rate_limit"]; exists {
			if rateLimitInt, ok := limit.(int); ok {
				return rateLimitInt
			}
		}
	}
	return 0 // No rate limiting
}
