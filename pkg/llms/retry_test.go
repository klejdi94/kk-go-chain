package llms

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	if config.MaxRetries != 3 {
		t.Errorf("Expected max retries 3, got %d", config.MaxRetries)
	}
	if config.BaseDelay != time.Second {
		t.Errorf("Expected base delay 1s, got %v", config.BaseDelay)
	}
	if config.MaxDelay != 30*time.Second {
		t.Errorf("Expected max delay 30s, got %v", config.MaxDelay)
	}
	if config.Multiplier != 2.0 {
		t.Errorf("Expected multiplier 2.0, got %f", config.Multiplier)
	}
	if !config.Jitter {
		t.Error("Expected jitter to be enabled")
	}
}

func TestIsRetryable(t *testing.T) {
	config := DefaultRetryConfig()

	tests := []struct {
		name      string
		err       error
		retryable bool
	}{
		{
			name:      "nil error",
			err:       nil,
			retryable: false,
		},
		{
			name:      "rate limit error",
			err:       errors.New("rate_limit_exceeded"),
			retryable: true,
		},
		{
			name:      "429 error",
			err:       errors.New("API request failed with status 429"),
			retryable: true,
		},
		{
			name:      "500 error",
			err:       errors.New("API request failed with status 500"),
			retryable: true,
		},
		{
			name:      "timeout error",
			err:       errors.New("timeout occurred"),
			retryable: true,
		},
		{
			name:      "non-retryable error",
			err:       errors.New("invalid API key"),
			retryable: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryErr, isRetryable := IsRetryable(tt.err, config)

			if isRetryable != tt.retryable {
				t.Errorf("Expected retryable %v, got %v", tt.retryable, isRetryable)
			}

			if tt.retryable && retryErr == nil {
				t.Error("Expected RetryableError to be non-nil for retryable error")
			}

			if !tt.retryable && retryErr != nil {
				t.Error("Expected RetryableError to be nil for non-retryable error")
			}
		})
	}
}

func TestExponentialBackoff(t *testing.T) {
	config := RetryConfig{
		BaseDelay:  time.Second,
		MaxDelay:   10 * time.Second,
		Multiplier: 2.0,
		Jitter:     false,
	}

	tests := []struct {
		attempt  int
		expected time.Duration
	}{
		{0, time.Second},
		{1, time.Second},
		{2, 2 * time.Second},
		{3, 4 * time.Second},
		{4, 8 * time.Second},
		{5, 10 * time.Second}, // capped at MaxDelay
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			delay := ExponentialBackoff(tt.attempt, config)
			if delay != tt.expected {
				t.Errorf("Attempt %d: expected delay %v, got %v", tt.attempt, tt.expected, delay)
			}
		})
	}
}

func TestRetryWithBackoff(t *testing.T) {
	config := RetryConfig{
		MaxRetries:      2,
		BaseDelay:       10 * time.Millisecond,
		MaxDelay:        100 * time.Millisecond,
		Multiplier:      2.0,
		Jitter:          false,
		RetryableErrors: []string{"retryable"},
	}

	t.Run("success on first attempt", func(t *testing.T) {
		attempts := 0
		err := RetryWithBackoff(context.Background(), config, func() error {
			attempts++
			return nil
		})

		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if attempts != 1 {
			t.Errorf("Expected 1 attempt, got %d", attempts)
		}
	})

	t.Run("success after retries", func(t *testing.T) {
		attempts := 0
		err := RetryWithBackoff(context.Background(), config, func() error {
			attempts++
			if attempts < 3 {
				return errors.New("retryable error")
			}
			return nil
		})

		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
		if attempts != 3 {
			t.Errorf("Expected 3 attempts, got %d", attempts)
		}
	})

	t.Run("max retries exceeded", func(t *testing.T) {
		attempts := 0
		err := RetryWithBackoff(context.Background(), config, func() error {
			attempts++
			return errors.New("retryable error")
		})

		if err == nil {
			t.Error("Expected error after max retries")
		}
		if attempts != 3 { // initial + 2 retries
			t.Errorf("Expected 3 attempts, got %d", attempts)
		}
	})

	t.Run("non-retryable error", func(t *testing.T) {
		attempts := 0
		err := RetryWithBackoff(context.Background(), config, func() error {
			attempts++
			return errors.New("authentication failed") // This should not match "retryable" pattern
		})

		if err == nil {
			t.Error("Expected error for non-retryable error")
		}
		if attempts != 1 {
			t.Errorf("Expected 1 attempt, got %d", attempts)
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // Cancel immediately

		err := RetryWithBackoff(ctx, config, func() error {
			return errors.New("retryable error")
		})

		if err != context.Canceled {
			t.Errorf("Expected context.Canceled, got %v", err)
		}
	})
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter(10) // 10 requests per second
	defer rl.Close()

	ctx := context.Background()

	// Should be able to get tokens immediately
	for i := 0; i < 10; i++ {
		if err := rl.Wait(ctx); err != nil {
			t.Errorf("Unexpected error on request %d: %v", i, err)
		}
	}

	// Next request should block briefly
	start := time.Now()
	if err := rl.Wait(ctx); err != nil {
		t.Errorf("Unexpected error: %v", err)
	}
	duration := time.Since(start)

	if duration < 50*time.Millisecond {
		t.Errorf("Expected some delay, got %v", duration)
	}
}

func TestRateLimiterContextCancellation(t *testing.T) {
	rl := NewRateLimiter(1)
	defer rl.Close()

	// Exhaust the token bucket
	rl.Wait(context.Background())

	// Cancel context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := rl.Wait(ctx)
	if err != context.Canceled {
		t.Errorf("Expected context.Canceled, got %v", err)
	}
}

func TestGetRetryConfig(t *testing.T) {
	customConfig := RetryConfig{
		MaxRetries: 5,
		BaseDelay:  2 * time.Second,
	}

	opts := &CallOptions{
		Metadata: map[string]any{
			"retry_config": customConfig,
		},
	}

	config := GetRetryConfig(opts)
	if config.MaxRetries != 5 {
		t.Errorf("Expected max retries 5, got %d", config.MaxRetries)
	}
	if config.BaseDelay != 2*time.Second {
		t.Errorf("Expected base delay 2s, got %v", config.BaseDelay)
	}
}

func TestGetRetryConfigDefault(t *testing.T) {
	opts := &CallOptions{}
	config := GetRetryConfig(opts)

	defaultConfig := DefaultRetryConfig()
	if config.MaxRetries != defaultConfig.MaxRetries {
		t.Errorf("Expected default max retries %d, got %d", defaultConfig.MaxRetries, config.MaxRetries)
	}
}
