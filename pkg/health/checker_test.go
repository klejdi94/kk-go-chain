package health

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type mockHealthCheck struct {
	name   string
	status Status
	err    error
	delay  time.Duration
}

func (m *mockHealthCheck) Name() string {
	return m.name
}

func (m *mockHealthCheck) Check(ctx context.Context) *CheckResult {
	if m.delay > 0 {
		time.Sleep(m.delay)
	}

	result := &CheckResult{
		Name:      m.name,
		Status:    m.status,
		Timestamp: time.Now(),
		Metadata:  make(map[string]any),
	}

	if m.err != nil {
		result.Error = m.err
		result.Status = StatusUnhealthy
		result.Message = m.err.Error()
	} else {
		result.Message = "Check passed"
	}

	return result
}

func TestNewHealthChecker(t *testing.T) {
	config := DefaultCheckConfig()
	checker := NewHealthChecker(config)

	if checker == nil {
		t.Fatal("Expected non-nil health checker")
	}
	if checker.checks == nil {
		t.Error("Expected checks map to be initialized")
	}
	if checker.config.Timeout != config.Timeout {
		t.Errorf("Config timeout = %v, want %v", checker.config.Timeout, config.Timeout)
	}
}

func TestHealthChecker_RegisterCheck(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	t.Run("successful registration", func(t *testing.T) {
		check := &mockHealthCheck{name: "test-check", status: StatusHealthy}
		err := checker.RegisterCheck(check)
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(checker.checks) != 1 {
			t.Errorf("Expected 1 check, got %d", len(checker.checks))
		}
	})

	t.Run("duplicate registration", func(t *testing.T) {
		check := &mockHealthCheck{name: "test-check", status: StatusHealthy}
		err := checker.RegisterCheck(check)
		if err == nil {
			t.Error("Expected error for duplicate registration")
		}
	})

	t.Run("empty name registration", func(t *testing.T) {
		check := &mockHealthCheck{name: "", status: StatusHealthy}
		err := checker.RegisterCheck(check)
		if err == nil {
			t.Error("Expected error for empty name")
		}
	})
}

func TestHealthChecker_UnregisterCheck(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	check := &mockHealthCheck{name: "test-check", status: StatusHealthy}
	checker.RegisterCheck(check)

	t.Run("successful unregistration", func(t *testing.T) {
		err := checker.UnregisterCheck("test-check")
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}

		if len(checker.checks) != 0 {
			t.Errorf("Expected 0 checks, got %d", len(checker.checks))
		}
	})

	t.Run("unregister non-existent check", func(t *testing.T) {
		err := checker.UnregisterCheck("non-existent")
		if err == nil {
			t.Error("Expected error for non-existent check")
		}
	})
}

func TestHealthChecker_RunCheck(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	t.Run("successful check", func(t *testing.T) {
		check := &mockHealthCheck{name: "test-check", status: StatusHealthy}
		checker.RegisterCheck(check)

		result, err := checker.RunCheck(context.Background(), "test-check")
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
		if result.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
		}
		if result.Name != "test-check" {
			t.Errorf("Name = %v, want %v", result.Name, "test-check")
		}
	})

	t.Run("check with error", func(t *testing.T) {
		check := &mockHealthCheck{
			name:   "error-check",
			status: StatusUnhealthy,
			err:    errors.New("check failed"),
		}
		checker.RegisterCheck(check)

		result, err := checker.RunCheck(context.Background(), "error-check")
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Error == nil {
			t.Error("Expected error in result")
		}
	})

	t.Run("non-existent check", func(t *testing.T) {
		_, err := checker.RunCheck(context.Background(), "non-existent")
		if err == nil {
			t.Error("Expected error for non-existent check")
		}
	})

	t.Run("timeout", func(t *testing.T) {
		config := DefaultCheckConfig()
		config.Timeout = 10 * time.Millisecond
		timeoutChecker := NewHealthChecker(config)

		check := &mockHealthCheck{
			name:   "slow-check",
			status: StatusHealthy,
			delay:  100 * time.Millisecond,
		}
		timeoutChecker.RegisterCheck(check)

		ctx := context.Background()
		result, err := timeoutChecker.RunCheck(ctx, "slow-check")
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
		if result.Duration < 10*time.Millisecond {
			t.Errorf("Expected duration >= 10ms, got %v", result.Duration)
		}
	})
}

func TestHealthChecker_RunAllChecks(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
	check2 := &mockHealthCheck{name: "check2", status: StatusDegraded}
	check3 := &mockHealthCheck{name: "check3", status: StatusUnhealthy, err: errors.New("failed")}

	checker.RegisterCheck(check1)
	checker.RegisterCheck(check2)
	checker.RegisterCheck(check3)

	results := checker.RunAllChecks(context.Background())

	if len(results) != 3 {
		t.Errorf("Expected 3 results, got %d", len(results))
	}

	if results["check1"].Status != StatusHealthy {
		t.Errorf("check1 status = %v, want %v", results["check1"].Status, StatusHealthy)
	}
	if results["check2"].Status != StatusDegraded {
		t.Errorf("check2 status = %v, want %v", results["check2"].Status, StatusDegraded)
	}
	if results["check3"].Status != StatusUnhealthy {
		t.Errorf("check3 status = %v, want %v", results["check3"].Status, StatusUnhealthy)
	}
}

func TestHealthChecker_GetStatus(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	t.Run("no checks", func(t *testing.T) {
		status := checker.GetStatus(context.Background())
		if status != StatusUnknown {
			t.Errorf("Status = %v, want %v", status, StatusUnknown)
		}
	})

	t.Run("all healthy", func(t *testing.T) {
		check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
		check2 := &mockHealthCheck{name: "check2", status: StatusHealthy}
		checker.RegisterCheck(check1)
		checker.RegisterCheck(check2)

		status := checker.GetStatus(context.Background())
		if status != StatusHealthy {
			t.Errorf("Status = %v, want %v", status, StatusHealthy)
		}

		checker.UnregisterCheck("check1")
		checker.UnregisterCheck("check2")
	})

	t.Run("has degraded", func(t *testing.T) {
		check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
		check2 := &mockHealthCheck{name: "check2", status: StatusDegraded}
		checker.RegisterCheck(check1)
		checker.RegisterCheck(check2)

		status := checker.GetStatus(context.Background())
		if status != StatusDegraded {
			t.Errorf("Status = %v, want %v", status, StatusDegraded)
		}

		checker.UnregisterCheck("check1")
		checker.UnregisterCheck("check2")
	})

	t.Run("has unhealthy", func(t *testing.T) {
		check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
		check2 := &mockHealthCheck{name: "check2", status: StatusUnhealthy}
		checker.RegisterCheck(check1)
		checker.RegisterCheck(check2)

		status := checker.GetStatus(context.Background())
		if status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", status, StatusUnhealthy)
		}

		checker.UnregisterCheck("check1")
		checker.UnregisterCheck("check2")
	})
}

func TestHealthChecker_GetReport(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
	check2 := &mockHealthCheck{name: "check2", status: StatusDegraded}
	check3 := &mockHealthCheck{name: "check3", status: StatusUnhealthy}

	checker.RegisterCheck(check1)
	checker.RegisterCheck(check2)
	checker.RegisterCheck(check3)

	report := checker.GetReport(context.Background())

	if report.Status != StatusUnhealthy {
		t.Errorf("Status = %v, want %v", report.Status, StatusUnhealthy)
	}
	if report.Summary.Total != 3 {
		t.Errorf("Total = %v, want %v", report.Summary.Total, 3)
	}
	if report.Summary.Healthy != 1 {
		t.Errorf("Healthy = %v, want %v", report.Summary.Healthy, 1)
	}
	if report.Summary.Degraded != 1 {
		t.Errorf("Degraded = %v, want %v", report.Summary.Degraded, 1)
	}
	if report.Summary.Unhealthy != 1 {
		t.Errorf("Unhealthy = %v, want %v", report.Summary.Unhealthy, 1)
	}
	if len(report.Checks) != 3 {
		t.Errorf("Checks count = %v, want %v", len(report.Checks), 3)
	}
}

func TestHealthChecker_ConcurrentAccess(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())

	var wg sync.WaitGroup
	numGoroutines := 10

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			checkName := fmt.Sprintf("check-%d", id)
			check := &mockHealthCheck{name: checkName, status: StatusHealthy}

			err := checker.RegisterCheck(check)
			if err != nil {
				t.Errorf("Failed to register check %s: %v", checkName, err)
				return
			}

			_, err = checker.RunCheck(context.Background(), checkName)
			if err != nil {
				t.Errorf("Failed to run check %s: %v", checkName, err)
			}
		}(i)
	}

	wg.Wait()

	results := checker.RunAllChecks(context.Background())
	if len(results) != numGoroutines {
		t.Errorf("Expected %d results, got %d", numGoroutines, len(results))
	}
}
