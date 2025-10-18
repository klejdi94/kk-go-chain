package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/health"
	"github.com/klejdi94/kk-go-chain/pkg/llms/openai"
)

func main() {
	ctx := context.Background()

	log.Println("🏥 KKGoChain Health Check Example")
	log.Println("================================")

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Printf("⚠️  Failed to load config: %v", err)
		cfg = &config.Config{
			Providers: make(map[string]config.ProviderConfig),
		}
	}

	checker := health.NewHealthChecker(health.DefaultCheckConfig())

	log.Println("📋 Registering health checks...")

	httpCheck := health.NewHTTPHealthCheck("google", "https://www.google.com").
		WithTimeout(10 * time.Second).
		WithExpectedStatus(200)

	if err := checker.RegisterCheck(httpCheck); err != nil {
		log.Printf("❌ Failed to register HTTP check: %v", err)
	} else {
		log.Println("✅ Registered Google HTTP health check")
	}

	dbCheck := health.NewDatabaseHealthCheck("mock-db", func(ctx context.Context) error {
		time.Sleep(100 * time.Millisecond)
		return nil
	})

	if err := checker.RegisterCheck(dbCheck); err != nil {
		log.Printf("❌ Failed to register DB check: %v", err)
	} else {
		log.Println("✅ Registered mock database health check")
	}

	if openaiConfig, exists := cfg.Providers["openai"]; exists && openaiConfig.APIKey != "" {
		llm := openai.New(openai.Config{
			APIKey: openaiConfig.APIKey,
			Model:  "gpt-3.5-turbo",
		})

		llmCheck := health.NewLLMHealthCheck("openai-llm", llm, health.DefaultCheckConfig())
		if err := checker.RegisterCheck(llmCheck); err != nil {
			log.Printf("❌ Failed to register LLM check: %v", err)
		} else {
			log.Println("✅ Registered OpenAI LLM health check")
		}
	} else {
		log.Println("⚠️  OpenAI API key not found, skipping LLM health check")
	}

	log.Println("\n🔍 Running individual health checks...")

	results := checker.RunAllChecks(ctx)
	for name, result := range results {
		status := "✅"
		if result.Status == health.StatusUnhealthy {
			status = "❌"
		} else if result.Status == health.StatusDegraded {
			status = "⚠️"
		}

		log.Printf("%s %s: %s (took %v)", status, name, result.Message, result.Duration)

		if result.Error != nil {
			log.Printf("   Error: %v", result.Error)
		}

		if len(result.Metadata) > 0 {
			log.Printf("   Metadata: %+v", result.Metadata)
		}
	}

	log.Println("\n📊 Overall health report...")

	report := checker.GetReport(ctx)
	log.Printf("Overall Status: %s", report.Status)
	log.Printf("Total Checks: %d", report.Summary.Total)
	log.Printf("Healthy: %d, Degraded: %d, Unhealthy: %d, Unknown: %d",
		report.Summary.Healthy,
		report.Summary.Degraded,
		report.Summary.Unhealthy,
		report.Summary.Unknown)
	log.Printf("Report generated in: %v", report.Duration)

	log.Println("\n🖥️  Starting health monitoring...")

	monitor := health.NewMonitor(checker, health.MonitorConfig{
		CheckInterval:     10 * time.Second,
		AlertThreshold:    2,
		RecoveryThreshold: 1,
		RetainHistory:     50,
		EnableAlerts:      true,
	})

	loggingListener := health.NewLoggingListener()
	metricsListener := health.NewMetricsListener()

	monitor.AddListener(loggingListener)
	monitor.AddListener(metricsListener)

	monitorCtx, cancelMonitor := context.WithTimeout(ctx, 30*time.Second)
	defer cancelMonitor()

	go func() {
		if err := monitor.Start(monitorCtx); err != nil {
			log.Printf("❌ Monitor error: %v", err)
		}
	}()

	log.Println("🌐 Starting health server on port 8080...")

	serverConfig := health.DefaultServerConfig()
	serverConfig.Port = 8080

	healthServer := health.NewHealthServer(checker, serverConfig)

	serverCtx, cancelServer := context.WithTimeout(ctx, 20*time.Second)
	defer cancelServer()

	go func() {
		if err := healthServer.Start(serverCtx); err != nil {
			log.Printf("❌ Health server error: %v", err)
		}
	}()

	log.Println("📡 Health endpoints available:")
	log.Println("   GET /health        - Overall health status")
	log.Println("   GET /health/live   - Liveness probe")
	log.Println("   GET /health/ready  - Readiness probe")
	log.Println("   GET /health/status - Detailed status of all checks")
	log.Println("   GET /health/report - Full health report with summary")

	time.Sleep(2 * time.Second)

	log.Println("\n🧪 Testing health endpoints...")

	endpoints := []string{
		"http://localhost:8080/health",
		"http://localhost:8080/health/live",
		"http://localhost:8080/health/ready",
		"http://localhost:8080/health/status",
		"http://localhost:8080/health/report",
	}

	client := &http.Client{Timeout: 5 * time.Second}

	for _, endpoint := range endpoints {
		resp, err := client.Get(endpoint)
		if err != nil {
			log.Printf("❌ Failed to call %s: %v", endpoint, err)
			continue
		}

		status := "✅"
		if resp.StatusCode >= 400 {
			status = "❌"
		} else if resp.StatusCode >= 300 {
			status = "⚠️"
		}

		log.Printf("%s %s -> %d %s", status, endpoint, resp.StatusCode, resp.Status)
		resp.Body.Close()
	}

	log.Println("\n📈 Health metrics after monitoring:")

	time.Sleep(12 * time.Second)

	for name := range results {
		healthy := metricsListener.GetHealthyCount(name)
		unhealthy := metricsListener.GetUnhealthyCount(name)
		log.Printf("📊 %s: %d healthy, %d unhealthy checks", name, healthy, unhealthy)
	}

	monitor.Stop()
	healthServer.Shutdown(ctx)

	log.Println("\n🎉 Health check example completed!")
	log.Println("💡 Try calling the endpoints manually:")
	log.Println("   curl http://localhost:8080/health")
	log.Println("   curl http://localhost:8080/health/report")
}
