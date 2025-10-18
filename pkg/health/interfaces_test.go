package health

import (
	"testing"
	"time"
)

func TestStatus(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   string
	}{
		{"healthy", StatusHealthy, "healthy"},
		{"unhealthy", StatusUnhealthy, "unhealthy"},
		{"degraded", StatusDegraded, "degraded"},
		{"unknown", StatusUnknown, "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.status) != tt.want {
				t.Errorf("Status = %v, want %v", tt.status, tt.want)
			}
		})
	}
}

func TestCheckResult(t *testing.T) {
	result := &CheckResult{
		Name:      "test-check",
		Status:    StatusHealthy,
		Message:   "All good",
		Duration:  100 * time.Millisecond,
		Timestamp: time.Now(),
		Metadata:  map[string]any{"key": "value"},
	}

	if result.Name != "test-check" {
		t.Errorf("Name = %v, want %v", result.Name, "test-check")
	}
	if result.Status != StatusHealthy {
		t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
	}
	if result.Message != "All good" {
		t.Errorf("Message = %v, want %v", result.Message, "All good")
	}
	if result.Duration != 100*time.Millisecond {
		t.Errorf("Duration = %v, want %v", result.Duration, 100*time.Millisecond)
	}
	if result.Metadata["key"] != "value" {
		t.Errorf("Metadata[key] = %v, want %v", result.Metadata["key"], "value")
	}
}

func TestHealthReport(t *testing.T) {
	summary := &HealthSummary{
		Total:     3,
		Healthy:   2,
		Unhealthy: 1,
		Degraded:  0,
		Unknown:   0,
	}

	report := &HealthReport{
		Status:    StatusUnhealthy,
		Timestamp: time.Now(),
		Duration:  500 * time.Millisecond,
		Summary:   summary,
		Checks:    make(map[string]*CheckResult),
	}

	if report.Status != StatusUnhealthy {
		t.Errorf("Status = %v, want %v", report.Status, StatusUnhealthy)
	}
	if report.Summary.Total != 3 {
		t.Errorf("Summary.Total = %v, want %v", report.Summary.Total, 3)
	}
	if report.Summary.Healthy != 2 {
		t.Errorf("Summary.Healthy = %v, want %v", report.Summary.Healthy, 2)
	}
	if report.Summary.Unhealthy != 1 {
		t.Errorf("Summary.Unhealthy = %v, want %v", report.Summary.Unhealthy, 1)
	}
}

func TestDefaultCheckConfig(t *testing.T) {
	config := DefaultCheckConfig()

	if config.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want %v", config.Timeout, 30*time.Second)
	}
	if config.Interval != 60*time.Second {
		t.Errorf("Interval = %v, want %v", config.Interval, 60*time.Second)
	}
	if config.RetryCount != 3 {
		t.Errorf("RetryCount = %v, want %v", config.RetryCount, 3)
	}
	if config.RetryDelay != 5*time.Second {
		t.Errorf("RetryDelay = %v, want %v", config.RetryDelay, 5*time.Second)
	}
	if config.FailureThreshold != 3 {
		t.Errorf("FailureThreshold = %v, want %v", config.FailureThreshold, 3)
	}
	if config.SuccessThreshold != 1 {
		t.Errorf("SuccessThreshold = %v, want %v", config.SuccessThreshold, 1)
	}
}
