package health

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

type DefaultHealthChecker struct {
	checks map[string]HealthCheck
	config CheckConfig
	mu     sync.RWMutex
}

func NewHealthChecker(config CheckConfig) *DefaultHealthChecker {
	return &DefaultHealthChecker{
		checks: make(map[string]HealthCheck),
		config: config,
	}
}

func (h *DefaultHealthChecker) RegisterCheck(check HealthCheck) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	name := check.Name()
	if name == "" {
		return fmt.Errorf("health check name cannot be empty")
	}

	if _, exists := h.checks[name]; exists {
		return fmt.Errorf("health check %s already registered", name)
	}

	h.checks[name] = check
	log.Printf("Health check registered: %s", name)
	return nil
}

func (h *DefaultHealthChecker) UnregisterCheck(name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.checks[name]; !exists {
		return fmt.Errorf("health check %s not found", name)
	}

	delete(h.checks, name)
	log.Printf("Health check unregistered: %s", name)
	return nil
}

func (h *DefaultHealthChecker) RunCheck(ctx context.Context, name string) (*CheckResult, error) {
	h.mu.RLock()
	check, exists := h.checks[name]
	h.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("health check %s not found", name)
	}

	ctx, cancel := context.WithTimeout(ctx, h.config.Timeout)
	defer cancel()

	start := time.Now()
	result := check.Check(ctx)
	result.Duration = time.Since(start)
	result.Timestamp = time.Now()

	if result.Status == StatusUnhealthy && result.Error != nil {
		log.Printf("Health check failed: %s - %v", name, result.Error)
	}

	return result, nil
}

func (h *DefaultHealthChecker) RunAllChecks(ctx context.Context) map[string]*CheckResult {
	h.mu.RLock()
	checks := make(map[string]HealthCheck, len(h.checks))
	for name, check := range h.checks {
		checks[name] = check
	}
	h.mu.RUnlock()

	results := make(map[string]*CheckResult)
	var wg sync.WaitGroup

	for name, check := range checks {
		wg.Add(1)
		go func(n string, c HealthCheck) {
			defer wg.Done()

			checkCtx, cancel := context.WithTimeout(ctx, h.config.Timeout)
			defer cancel()

			start := time.Now()
			result := c.Check(checkCtx)
			result.Duration = time.Since(start)
			result.Timestamp = time.Now()

			h.mu.Lock()
			results[n] = result
			h.mu.Unlock()

			if result.Status == StatusUnhealthy && result.Error != nil {
				log.Printf("Health check failed: %s - %v", n, result.Error)
			}
		}(name, check)
	}

	wg.Wait()
	return results
}

func (h *DefaultHealthChecker) GetStatus(ctx context.Context) Status {
	results := h.RunAllChecks(ctx)

	if len(results) == 0 {
		return StatusUnknown
	}

	hasUnhealthy := false
	hasDegraded := false

	for _, result := range results {
		switch result.Status {
		case StatusUnhealthy:
			hasUnhealthy = true
		case StatusDegraded:
			hasDegraded = true
		}
	}

	if hasUnhealthy {
		return StatusUnhealthy
	}
	if hasDegraded {
		return StatusDegraded
	}
	return StatusHealthy
}

func (h *DefaultHealthChecker) GetReport(ctx context.Context) *HealthReport {
	start := time.Now()
	results := h.RunAllChecks(ctx)
	duration := time.Since(start)

	summary := &HealthSummary{
		Total: len(results),
	}

	for _, result := range results {
		switch result.Status {
		case StatusHealthy:
			summary.Healthy++
		case StatusUnhealthy:
			summary.Unhealthy++
		case StatusDegraded:
			summary.Degraded++
		case StatusUnknown:
			summary.Unknown++
		}
	}

	status := StatusHealthy
	if summary.Unhealthy > 0 {
		status = StatusUnhealthy
	} else if summary.Degraded > 0 {
		status = StatusDegraded
	} else if summary.Unknown > 0 {
		status = StatusUnknown
	}

	return &HealthReport{
		Status:    status,
		Timestamp: time.Now(),
		Duration:  duration,
		Checks:    results,
		Summary:   summary,
	}
}
