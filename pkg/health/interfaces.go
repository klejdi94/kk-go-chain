package health

import (
	"context"
	"time"
)

type Status string

const (
	StatusHealthy   Status = "healthy"
	StatusUnhealthy Status = "unhealthy"
	StatusDegraded  Status = "degraded"
	StatusUnknown   Status = "unknown"
)

type CheckResult struct {
	Name      string         `json:"name"`
	Status    Status         `json:"status"`
	Message   string         `json:"message,omitempty"`
	Duration  time.Duration  `json:"duration"`
	Timestamp time.Time      `json:"timestamp"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	Error     error          `json:"error,omitempty"`
}

type HealthCheck interface {
	Name() string
	Check(ctx context.Context) *CheckResult
}

type HealthChecker interface {
	RegisterCheck(check HealthCheck) error
	UnregisterCheck(name string) error
	RunCheck(ctx context.Context, name string) (*CheckResult, error)
	RunAllChecks(ctx context.Context) map[string]*CheckResult
	GetStatus(ctx context.Context) Status
	GetReport(ctx context.Context) *HealthReport
}

type HealthReport struct {
	Status    Status                  `json:"status"`
	Timestamp time.Time               `json:"timestamp"`
	Duration  time.Duration           `json:"duration"`
	Checks    map[string]*CheckResult `json:"checks"`
	Summary   *HealthSummary          `json:"summary"`
}

type HealthSummary struct {
	Total     int `json:"total"`
	Healthy   int `json:"healthy"`
	Unhealthy int `json:"unhealthy"`
	Degraded  int `json:"degraded"`
	Unknown   int `json:"unknown"`
}

type CheckConfig struct {
	Timeout          time.Duration `json:"timeout" yaml:"timeout"`
	Interval         time.Duration `json:"interval" yaml:"interval"`
	RetryCount       int           `json:"retry_count" yaml:"retry_count"`
	RetryDelay       time.Duration `json:"retry_delay" yaml:"retry_delay"`
	FailureThreshold int           `json:"failure_threshold" yaml:"failure_threshold"`
	SuccessThreshold int           `json:"success_threshold" yaml:"success_threshold"`
}

func DefaultCheckConfig() CheckConfig {
	return CheckConfig{
		Timeout:          30 * time.Second,
		Interval:         60 * time.Second,
		RetryCount:       3,
		RetryDelay:       5 * time.Second,
		FailureThreshold: 3,
		SuccessThreshold: 1,
	}
}
