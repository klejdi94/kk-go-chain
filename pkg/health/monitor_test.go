package health

import (
	"context"
	"sync"
	"testing"
	"time"
)

type mockStatusListener struct {
	statusChanges []StatusChange
	alerts        []Alert
	mu            sync.Mutex
}

type StatusChange struct {
	Name      string
	OldStatus Status
	NewStatus Status
	Result    *CheckResult
}

type Alert struct {
	Name   string
	Result *CheckResult
}

func (m *mockStatusListener) OnStatusChange(name string, oldStatus, newStatus Status, result *CheckResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.statusChanges = append(m.statusChanges, StatusChange{
		Name:      name,
		OldStatus: oldStatus,
		NewStatus: newStatus,
		Result:    result,
	})
}

func (m *mockStatusListener) OnAlert(name string, result *CheckResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.alerts = append(m.alerts, Alert{
		Name:   name,
		Result: result,
	})
}

func (m *mockStatusListener) GetStatusChanges() []StatusChange {
	m.mu.Lock()
	defer m.mu.Unlock()
	changes := make([]StatusChange, len(m.statusChanges))
	copy(changes, m.statusChanges)
	return changes
}

func (m *mockStatusListener) GetAlerts() []Alert {
	m.mu.Lock()
	defer m.mu.Unlock()
	alerts := make([]Alert, len(m.alerts))
	copy(alerts, m.alerts)
	return alerts
}

func TestNewMonitor(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultMonitorConfig()
	monitor := NewMonitor(checker, config)

	if monitor == nil {
		t.Fatal("Expected non-nil monitor")
	}
	if monitor.checker != checker {
		t.Error("Expected checker to be set")
	}
	if monitor.config.CheckInterval != config.CheckInterval {
		t.Errorf("CheckInterval = %v, want %v", monitor.config.CheckInterval, config.CheckInterval)
	}
	if monitor.running {
		t.Error("Expected monitor to not be running initially")
	}
}

func TestDefaultMonitorConfig(t *testing.T) {
	config := DefaultMonitorConfig()

	if config.CheckInterval != 60*time.Second {
		t.Errorf("CheckInterval = %v, want %v", config.CheckInterval, 60*time.Second)
	}
	if config.AlertThreshold != 3 {
		t.Errorf("AlertThreshold = %v, want %v", config.AlertThreshold, 3)
	}
	if config.RecoveryThreshold != 2 {
		t.Errorf("RecoveryThreshold = %v, want %v", config.RecoveryThreshold, 2)
	}
	if config.RetainHistory != 100 {
		t.Errorf("RetainHistory = %v, want %v", config.RetainHistory, 100)
	}
	if !config.EnableAlerts {
		t.Error("Expected EnableAlerts to be true")
	}
}

func TestMonitor_AddListener(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	monitor := NewMonitor(checker, DefaultMonitorConfig())

	listener1 := &mockStatusListener{}
	listener2 := &mockStatusListener{}

	monitor.AddListener(listener1)
	monitor.AddListener(listener2)

	if len(monitor.listeners) != 2 {
		t.Errorf("Expected 2 listeners, got %d", len(monitor.listeners))
	}
}

func TestMonitor_StartStop(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultMonitorConfig()
	config.CheckInterval = 10 * time.Millisecond
	monitor := NewMonitor(checker, config)

	if monitor.IsRunning() {
		t.Error("Expected monitor to not be running initially")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- monitor.Start(ctx)
	}()

	time.Sleep(50 * time.Millisecond)

	if !monitor.IsRunning() {
		t.Error("Expected monitor to be running")
	}

	monitor.Stop()

	select {
	case err := <-errCh:
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Monitor did not stop in time")
	}

	if monitor.IsRunning() {
		t.Error("Expected monitor to not be running after stop")
	}
}

func TestMonitor_AlertNotification(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultMonitorConfig()
	config.CheckInterval = 10 * time.Millisecond
	config.EnableAlerts = true
	monitor := NewMonitor(checker, config)

	unhealthyCheck := &mockHealthCheck{
		name:   "unhealthy-check",
		status: StatusUnhealthy,
	}
	checker.RegisterCheck(unhealthyCheck)

	listener := &mockStatusListener{}
	monitor.AddListener(listener)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	go monitor.Start(ctx)

	time.Sleep(50 * time.Millisecond)

	alerts := listener.GetAlerts()
	if len(alerts) == 0 {
		t.Error("Expected at least one alert")
	}

	if len(alerts) > 0 && alerts[0].Name != "unhealthy-check" {
		t.Errorf("Alert name = %v, want %v", alerts[0].Name, "unhealthy-check")
	}
}

func TestLoggingListener(t *testing.T) {
	listener := NewLoggingListener()

	if listener == nil {
		t.Fatal("Expected non-nil logging listener")
	}

	result := &CheckResult{
		Name:    "test-check",
		Status:  StatusHealthy,
		Message: "All good",
	}

	listener.OnStatusChange("test-check", StatusUnknown, StatusHealthy, result)
	listener.OnAlert("test-check", result)
}

func TestMetricsListener(t *testing.T) {
	listener := NewMetricsListener()

	if listener == nil {
		t.Fatal("Expected non-nil metrics listener")
	}

	result := &CheckResult{
		Name:    "test-check",
		Status:  StatusHealthy,
		Message: "All good",
	}

	listener.OnStatusChange("test-check", StatusUnknown, StatusHealthy, result)
	listener.OnStatusChange("test-check", StatusHealthy, StatusUnhealthy, result)
	listener.OnAlert("test-check", result)

	healthyCount := listener.GetHealthyCount("test-check")
	if healthyCount != 1 {
		t.Errorf("HealthyCount = %v, want %v", healthyCount, 1)
	}

	unhealthyCount := listener.GetUnhealthyCount("test-check")
	if unhealthyCount != 2 {
		t.Errorf("UnhealthyCount = %v, want %v", unhealthyCount, 2)
	}

	nonExistentCount := listener.GetHealthyCount("non-existent")
	if nonExistentCount != 0 {
		t.Errorf("NonExistentCount = %v, want %v", nonExistentCount, 0)
	}
}

func TestMonitor_ConcurrentAccess(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultMonitorConfig()
	config.CheckInterval = 5 * time.Millisecond
	monitor := NewMonitor(checker, config)

	var wg sync.WaitGroup
	numGoroutines := 10

	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			listener := &mockStatusListener{}
			monitor.AddListener(listener)

			time.Sleep(10 * time.Millisecond)
		}(i)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	go monitor.Start(ctx)

	wg.Wait()

	if len(monitor.listeners) != numGoroutines {
		t.Errorf("Expected %d listeners, got %d", numGoroutines, len(monitor.listeners))
	}
}
