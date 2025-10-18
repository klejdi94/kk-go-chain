package health

import (
	"context"
	"log"
	"sync"
	"time"
)

type Monitor struct {
	checker   HealthChecker
	config    MonitorConfig
	running   bool
	stopCh    chan struct{}
	mu        sync.RWMutex
	listeners []StatusListener
}

type MonitorConfig struct {
	CheckInterval     time.Duration `json:"check_interval" yaml:"check_interval"`
	AlertThreshold    int           `json:"alert_threshold" yaml:"alert_threshold"`
	RecoveryThreshold int           `json:"recovery_threshold" yaml:"recovery_threshold"`
	RetainHistory     int           `json:"retain_history" yaml:"retain_history"`
	EnableAlerts      bool          `json:"enable_alerts" yaml:"enable_alerts"`
}

type StatusListener interface {
	OnStatusChange(name string, oldStatus, newStatus Status, result *CheckResult)
	OnAlert(name string, result *CheckResult)
}

type StatusHistory struct {
	Name    string         `json:"name"`
	Results []*CheckResult `json:"results"`
}

func NewMonitor(checker HealthChecker, config MonitorConfig) *Monitor {
	return &Monitor{
		checker:   checker,
		config:    config,
		stopCh:    make(chan struct{}),
		listeners: make([]StatusListener, 0),
	}
}

func DefaultMonitorConfig() MonitorConfig {
	return MonitorConfig{
		CheckInterval:     60 * time.Second,
		AlertThreshold:    3,
		RecoveryThreshold: 2,
		RetainHistory:     100,
		EnableAlerts:      true,
	}
}

func (m *Monitor) AddListener(listener StatusListener) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listeners = append(m.listeners, listener)
}

func (m *Monitor) Start(ctx context.Context) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	m.running = true
	m.mu.Unlock()

	log.Printf("Health monitor started with interval: %v", m.config.CheckInterval)

	ticker := time.NewTicker(m.config.CheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("Health monitor stopped: context cancelled")
			return ctx.Err()
		case <-m.stopCh:
			log.Printf("Health monitor stopped")
			return nil
		case <-ticker.C:
			m.runChecks(ctx)
		}
	}
}

func (m *Monitor) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return
	}

	m.running = false
	close(m.stopCh)
}

func (m *Monitor) IsRunning() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.running
}

func (m *Monitor) runChecks(ctx context.Context) {
	results := m.checker.RunAllChecks(ctx)

	for name, result := range results {
		if result.Status == StatusUnhealthy && m.config.EnableAlerts {
			m.notifyAlert(name, result)
		}
	}
}

func (m *Monitor) notifyAlert(name string, result *CheckResult) {
	m.mu.RLock()
	listeners := make([]StatusListener, len(m.listeners))
	copy(listeners, m.listeners)
	m.mu.RUnlock()

	for _, listener := range listeners {
		go func(l StatusListener) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Health monitor listener panic: %v", r)
				}
			}()
			l.OnAlert(name, result)
		}(listener)
	}
}

type LoggingListener struct{}

func NewLoggingListener() *LoggingListener {
	return &LoggingListener{}
}

func (l *LoggingListener) OnStatusChange(name string, oldStatus, newStatus Status, result *CheckResult) {
	log.Printf("Health status changed for %s: %s -> %s (%s)", name, oldStatus, newStatus, result.Message)
}

func (l *LoggingListener) OnAlert(name string, result *CheckResult) {
	log.Printf("Health alert for %s: %s (error: %v)", name, result.Message, result.Error)
}

type MetricsListener struct {
	healthyCount   map[string]int
	unhealthyCount map[string]int
	mu             sync.RWMutex
}

func NewMetricsListener() *MetricsListener {
	return &MetricsListener{
		healthyCount:   make(map[string]int),
		unhealthyCount: make(map[string]int),
	}
}

func (m *MetricsListener) OnStatusChange(name string, oldStatus, newStatus Status, result *CheckResult) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch newStatus {
	case StatusHealthy:
		m.healthyCount[name]++
	case StatusUnhealthy:
		m.unhealthyCount[name]++
	}
}

func (m *MetricsListener) OnAlert(name string, result *CheckResult) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.unhealthyCount[name]++
}

func (m *MetricsListener) GetHealthyCount(name string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.healthyCount[name]
}

func (m *MetricsListener) GetUnhealthyCount(name string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.unhealthyCount[name]
}
