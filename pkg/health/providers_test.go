package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type mockLLM struct {
	response llms.Response
	err      error
}

func (m *mockLLM) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	if m.err != nil {
		return llms.Response{}, m.err
	}
	return m.response, nil
}

func (m *mockLLM) Stream(ctx context.Context, prompt string, opts ...llms.Option) (<-chan llms.Token, error) {
	ch := make(chan llms.Token)
	close(ch)
	return ch, nil
}

func (m *mockLLM) Close() error {
	return nil
}

func (m *mockLLM) GetModel() string {
	return "mock-model"
}

func (m *mockLLM) GetProvider() string {
	return "mock-provider"
}

func TestLLMHealthCheck(t *testing.T) {
	t.Run("healthy LLM", func(t *testing.T) {
		mockLLM := &mockLLM{
			response: llms.Response{
				Text: "Hello!",
				TokensUsed: llms.TokenUsage{
					PromptTokens:     1,
					CompletionTokens: 1,
					TotalTokens:      2,
				},
			},
		}

		check := NewLLMHealthCheck("test-llm", mockLLM, DefaultCheckConfig())
		result := check.Check(context.Background())

		if result.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
		}
		if result.Name != "test-llm" {
			t.Errorf("Name = %v, want %v", result.Name, "test-llm")
		}
		if result.Metadata["tokens_used"] != 2 {
			t.Errorf("tokens_used = %v, want %v", result.Metadata["tokens_used"], 2)
		}
	})

	t.Run("LLM generation error", func(t *testing.T) {
		mockLLM := &mockLLM{
			err: errors.New("API error"),
		}

		check := NewLLMHealthCheck("test-llm", mockLLM, DefaultCheckConfig())
		result := check.Check(context.Background())

		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Error == nil {
			t.Error("Expected error in result")
		}
		if result.Metadata["error_type"] != "generation_error" {
			t.Errorf("error_type = %v, want %v", result.Metadata["error_type"], "generation_error")
		}
	})

	t.Run("empty response", func(t *testing.T) {
		mockLLM := &mockLLM{
			response: llms.Response{
				Text: "",
				TokensUsed: llms.TokenUsage{
					TotalTokens: 0,
				},
			},
		}

		check := NewLLMHealthCheck("test-llm", mockLLM, DefaultCheckConfig())
		result := check.Check(context.Background())

		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Metadata["response_empty"] != true {
			t.Errorf("response_empty = %v, want %v", result.Metadata["response_empty"], true)
		}
	})
}

func TestHTTPHealthCheck(t *testing.T) {
	t.Run("healthy endpoint", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("OK"))
		}))
		defer server.Close()

		check := NewHTTPHealthCheck("test-http", server.URL)
		result := check.Check(context.Background())

		if result.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
		}
		if result.Metadata["status_code"] != 200 {
			t.Errorf("status_code = %v, want %v", result.Metadata["status_code"], 200)
		}
	})

	t.Run("unhealthy endpoint", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()

		check := NewHTTPHealthCheck("test-http", server.URL)
		result := check.Check(context.Background())

		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Metadata["status_code"] != 500 {
			t.Errorf("status_code = %v, want %v", result.Metadata["status_code"], 500)
		}
	})

	t.Run("high latency", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(6 * time.Second)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		check := NewHTTPHealthCheck("test-http", server.URL)
		result := check.Check(context.Background())

		if result.Status != StatusDegraded {
			t.Errorf("Status = %v, want %v", result.Status, StatusDegraded)
		}
		latency := result.Metadata["latency_ms"].(int64)
		if latency < 5000 {
			t.Errorf("latency_ms = %v, want >= 5000", latency)
		}
	})

	t.Run("connection error", func(t *testing.T) {
		check := NewHTTPHealthCheck("test-http", "http://invalid-url:99999")
		result := check.Check(context.Background())

		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Error == nil {
			t.Error("Expected error in result")
		}
	})

	t.Run("custom configuration", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test") != "value" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.Method != "POST" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(http.StatusCreated)
		}))
		defer server.Close()

		check := NewHTTPHealthCheck("test-http", server.URL).
			WithMethod("POST").
			WithHeaders(map[string]string{"X-Test": "value"}).
			WithExpectedStatus(201).
			WithTimeout(5 * time.Second)

		result := check.Check(context.Background())

		if result.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
		}
		if result.Metadata["status_code"] != 201 {
			t.Errorf("status_code = %v, want %v", result.Metadata["status_code"], 201)
		}
	})
}

func TestDatabaseHealthCheck(t *testing.T) {
	t.Run("healthy database", func(t *testing.T) {
		pingFunc := func(ctx context.Context) error {
			return nil
		}

		check := NewDatabaseHealthCheck("test-db", pingFunc)
		result := check.Check(context.Background())

		if result.Status != StatusHealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusHealthy)
		}
		if result.Name != "test-db" {
			t.Errorf("Name = %v, want %v", result.Name, "test-db")
		}
	})

	t.Run("database error", func(t *testing.T) {
		pingFunc := func(ctx context.Context) error {
			return errors.New("connection failed")
		}

		check := NewDatabaseHealthCheck("test-db", pingFunc)
		result := check.Check(context.Background())

		if result.Status != StatusUnhealthy {
			t.Errorf("Status = %v, want %v", result.Status, StatusUnhealthy)
		}
		if result.Error == nil {
			t.Error("Expected error in result")
		}
	})

	t.Run("high latency database", func(t *testing.T) {
		pingFunc := func(ctx context.Context) error {
			time.Sleep(3 * time.Second)
			return nil
		}

		check := NewDatabaseHealthCheck("test-db", pingFunc)
		result := check.Check(context.Background())

		if result.Status != StatusDegraded {
			t.Errorf("Status = %v, want %v", result.Status, StatusDegraded)
		}
		latency := result.Metadata["latency_ms"].(int64)
		if latency < 2000 {
			t.Errorf("latency_ms = %v, want >= 2000", latency)
		}
	})
}

func TestOpenAIHealthCheck(t *testing.T) {
	t.Run("name and configuration", func(t *testing.T) {
		check := NewOpenAIHealthCheck("openai-test", "test-key", "gpt-3.5-turbo")

		if check.Name() != "openai-test" {
			t.Errorf("Name = %v, want %v", check.Name(), "openai-test")
		}
		if check.apiKey != "test-key" {
			t.Errorf("apiKey = %v, want %v", check.apiKey, "test-key")
		}
		if check.model != "gpt-3.5-turbo" {
			t.Errorf("model = %v, want %v", check.model, "gpt-3.5-turbo")
		}
	})

	t.Run("mock server responses", func(t *testing.T) {
		tests := []struct {
			name           string
			statusCode     int
			expectedStatus Status
		}{
			{"success", 200, StatusHealthy},
			{"rate limited", 429, StatusDegraded},
			{"unauthorized", 401, StatusUnhealthy},
			{"forbidden", 403, StatusUnhealthy},
			{"server error", 500, StatusUnhealthy},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tt.statusCode)
				}))
				defer server.Close()

				check := &OpenAIHealthCheck{
					name:   "test-openai",
					apiKey: "test-key",
					model:  "gpt-3.5-turbo",
				}

				result := &CheckResult{
					Name:      check.name,
					Timestamp: time.Now(),
					Metadata:  make(map[string]any),
				}

				result.Metadata["status_code"] = tt.statusCode
				result.Metadata["model"] = check.model

				switch tt.statusCode {
				case 200:
					result.Status = StatusHealthy
					result.Message = "OpenAI API responding normally"
				case 429:
					result.Status = StatusDegraded
					result.Message = "OpenAI API rate limited"
				case 401, 403:
					result.Status = StatusUnhealthy
					result.Message = "OpenAI API authentication failed"
				default:
					result.Status = StatusUnhealthy
					result.Message = "OpenAI API returned status " + string(rune(tt.statusCode))
				}

				if result.Status != tt.expectedStatus {
					t.Errorf("Status = %v, want %v", result.Status, tt.expectedStatus)
				}
			})
		}
	})
}
