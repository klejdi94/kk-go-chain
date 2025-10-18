package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewHealthServer(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultServerConfig()
	healthServer := NewHealthServer(checker, config)

	if healthServer == nil {
		t.Fatal("Expected non-nil health server")
	}
	if healthServer.checker != checker {
		t.Error("Expected checker to be set")
	}
	if healthServer.config.Port != config.Port {
		t.Errorf("Port = %v, want %v", healthServer.config.Port, config.Port)
	}
}

func TestDefaultServerConfig(t *testing.T) {
	config := DefaultServerConfig()

	if config.Port != 8080 {
		t.Errorf("Port = %v, want %v", config.Port, 8080)
	}
	if config.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, want %v", config.ReadTimeout, 10*time.Second)
	}
	if config.WriteTimeout != 10*time.Second {
		t.Errorf("WriteTimeout = %v, want %v", config.WriteTimeout, 10*time.Second)
	}
	if config.ShutdownTimeout != 30*time.Second {
		t.Errorf("ShutdownTimeout = %v, want %v", config.ShutdownTimeout, 30*time.Second)
	}
	if !config.EnableCORS {
		t.Error("Expected EnableCORS to be true")
	}
}

func TestHealthServer_HandleHealth(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		checks         []HealthCheck
		expectedStatus int
		expectedHealth Status
	}{
		{
			name:           "GET healthy",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusHealthy}},
			expectedStatus: http.StatusOK,
			expectedHealth: StatusHealthy,
		},
		{
			name:           "GET degraded",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusDegraded}},
			expectedStatus: http.StatusOK,
			expectedHealth: StatusDegraded,
		},
		{
			name:           "GET unhealthy",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusUnhealthy}},
			expectedStatus: http.StatusServiceUnavailable,
			expectedHealth: StatusUnhealthy,
		},
		{
			name:           "POST method not allowed",
			method:         "POST",
			checks:         []HealthCheck{},
			expectedStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := NewHealthChecker(DefaultCheckConfig())
			for _, check := range tt.checks {
				checker.RegisterCheck(check)
			}
			healthServer := NewHealthServer(checker, DefaultServerConfig())

			req := httptest.NewRequest(tt.method, "/health", nil)
			w := httptest.NewRecorder()

			healthServer.handleHealth(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Status = %v, want %v", w.Code, tt.expectedStatus)
			}

			if tt.method == "GET" && tt.expectedStatus != http.StatusMethodNotAllowed {
				var response map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if response["status"] != string(tt.expectedHealth) {
					t.Errorf("Health status = %v, want %v", response["status"], tt.expectedHealth)
				}

				if response["timestamp"] == nil {
					t.Error("Expected timestamp in response")
				}
			}
		})
	}
}

func TestHealthServer_HandleLiveness(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	healthServer := NewHealthServer(checker, DefaultServerConfig())

	tests := []struct {
		name           string
		method         string
		expectedStatus int
	}{
		{"GET liveness", "GET", http.StatusOK},
		{"POST method not allowed", "POST", http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/health/live", nil)
			w := httptest.NewRecorder()

			healthServer.handleLiveness(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Status = %v, want %v", w.Code, tt.expectedStatus)
			}

			if tt.method == "GET" {
				var response map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if response["status"] != "alive" {
					t.Errorf("Status = %v, want %v", response["status"], "alive")
				}
			}
		})
	}
}

func TestHealthServer_HandleReadiness(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		checks         []HealthCheck
		expectedStatus int
		expectedReady  bool
	}{
		{
			name:           "GET ready healthy",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusHealthy}},
			expectedStatus: http.StatusOK,
			expectedReady:  true,
		},
		{
			name:           "GET ready degraded",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusDegraded}},
			expectedStatus: http.StatusOK,
			expectedReady:  true,
		},
		{
			name:           "GET not ready",
			method:         "GET",
			checks:         []HealthCheck{&mockHealthCheck{name: "test", status: StatusUnhealthy}},
			expectedStatus: http.StatusServiceUnavailable,
			expectedReady:  false,
		},
		{
			name:           "POST method not allowed",
			method:         "POST",
			checks:         []HealthCheck{},
			expectedStatus: http.StatusMethodNotAllowed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := NewHealthChecker(DefaultCheckConfig())
			for _, check := range tt.checks {
				checker.RegisterCheck(check)
			}
			healthServer := NewHealthServer(checker, DefaultServerConfig())

			req := httptest.NewRequest(tt.method, "/health/ready", nil)
			w := httptest.NewRecorder()

			healthServer.handleReadiness(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Status = %v, want %v", w.Code, tt.expectedStatus)
			}

			if tt.method == "GET" && tt.expectedStatus != http.StatusMethodNotAllowed {
				var response map[string]any
				if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
					t.Fatalf("Failed to unmarshal response: %v", err)
				}

				if response["ready"] != tt.expectedReady {
					t.Errorf("Ready = %v, want %v", response["ready"], tt.expectedReady)
				}
			}
		})
	}
}

func TestHealthServer_HandleStatus(t *testing.T) {
	t.Run("all checks", func(t *testing.T) {
		checker := NewHealthChecker(DefaultCheckConfig())
		check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
		check2 := &mockHealthCheck{name: "check2", status: StatusUnhealthy}
		checker.RegisterCheck(check1)
		checker.RegisterCheck(check2)

		healthServer := NewHealthServer(checker, DefaultServerConfig())

		req := httptest.NewRequest("GET", "/health/status", nil)
		w := httptest.NewRecorder()

		healthServer.handleStatus(w, req)

		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("Status = %v, want %v", w.Code, http.StatusServiceUnavailable)
		}

		var response map[string]*CheckResult
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}

		if len(response) != 2 {
			t.Errorf("Response length = %v, want %v", len(response), 2)
		}

		if response["check1"].Status != StatusHealthy {
			t.Errorf("check1 status = %v, want %v", response["check1"].Status, StatusHealthy)
		}
		if response["check2"].Status != StatusUnhealthy {
			t.Errorf("check2 status = %v, want %v", response["check2"].Status, StatusUnhealthy)
		}
	})

	t.Run("specific check", func(t *testing.T) {
		checker := NewHealthChecker(DefaultCheckConfig())
		check := &mockHealthCheck{name: "specific-check", status: StatusHealthy}
		checker.RegisterCheck(check)

		healthServer := NewHealthServer(checker, DefaultServerConfig())

		req := httptest.NewRequest("GET", "/health/status?check=specific-check", nil)
		w := httptest.NewRecorder()

		healthServer.handleStatus(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Status = %v, want %v", w.Code, http.StatusOK)
		}

		var response CheckResult
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}

		if response.Name != "specific-check" {
			t.Errorf("Name = %v, want %v", response.Name, "specific-check")
		}
		if response.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", response.Status, StatusHealthy)
		}
	})

	t.Run("non-existent check", func(t *testing.T) {
		checker := NewHealthChecker(DefaultCheckConfig())
		healthServer := NewHealthServer(checker, DefaultServerConfig())

		req := httptest.NewRequest("GET", "/health/status?check=non-existent", nil)
		w := httptest.NewRecorder()

		healthServer.handleStatus(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Status = %v, want %v", w.Code, http.StatusNotFound)
		}
	})
}

func TestHealthServer_HandleReport(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	check1 := &mockHealthCheck{name: "check1", status: StatusHealthy}
	check2 := &mockHealthCheck{name: "check2", status: StatusDegraded}
	check3 := &mockHealthCheck{name: "check3", status: StatusUnhealthy}
	checker.RegisterCheck(check1)
	checker.RegisterCheck(check2)
	checker.RegisterCheck(check3)

	healthServer := NewHealthServer(checker, DefaultServerConfig())

	req := httptest.NewRequest("GET", "/health/report", nil)
	w := httptest.NewRecorder()

	healthServer.handleReport(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("Status = %v, want %v", w.Code, http.StatusServiceUnavailable)
	}

	var response HealthReport
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if response.Status != StatusUnhealthy {
		t.Errorf("Status = %v, want %v", response.Status, StatusUnhealthy)
	}
	if response.Summary.Total != 3 {
		t.Errorf("Total = %v, want %v", response.Summary.Total, 3)
	}
	if response.Summary.Healthy != 1 {
		t.Errorf("Healthy = %v, want %v", response.Summary.Healthy, 1)
	}
	if response.Summary.Degraded != 1 {
		t.Errorf("Degraded = %v, want %v", response.Summary.Degraded, 1)
	}
	if response.Summary.Unhealthy != 1 {
		t.Errorf("Unhealthy = %v, want %v", response.Summary.Unhealthy, 1)
	}
	if len(response.Checks) != 3 {
		t.Errorf("Checks count = %v, want %v", len(response.Checks), 3)
	}
}

func TestHealthServer_CORSMiddleware(t *testing.T) {
	checker := NewHealthChecker(DefaultCheckConfig())
	config := DefaultServerConfig()
	config.EnableCORS = true
	healthServer := NewHealthServer(checker, config)

	t.Run("OPTIONS request", func(t *testing.T) {
		req := httptest.NewRequest("OPTIONS", "/health", nil)
		w := httptest.NewRecorder()

		handler := healthServer.corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Status = %v, want %v", w.Code, http.StatusOK)
		}

		if w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Error("Expected CORS headers to be set")
		}
	})

	t.Run("GET request with CORS", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/health", nil)
		w := httptest.NewRecorder()

		nextCalled := false
		handler := healthServer.corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
			nextCalled = true
			w.WriteHeader(http.StatusOK)
		})
		handler(w, req)

		if !nextCalled {
			t.Error("Expected next handler to be called")
		}

		if w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Error("Expected CORS headers to be set")
		}
	})
}
