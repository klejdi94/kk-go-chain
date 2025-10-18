package main

import (
	"context"
	"encoding/json"
	"log"

	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/llms/openai"
	"github.com/klejdi94/kk-go-chain/pkg/tools"
	"github.com/klejdi94/kk-go-chain/pkg/tracing"
)

func main() {
	ctx := context.Background()

	log.Println("🤖 KKGoChain Function Calling Example")
	log.Println("====================================")

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Printf("⚠️  Failed to load config: %v", err)
		cfg = &config.Config{
			Providers: make(map[string]config.ProviderConfig),
		}
	}

	var llm *openai.Client
	if openaiConfig, exists := cfg.Providers["openai"]; exists && openaiConfig.APIKey != "" {
		llm = openai.New(openai.Config{
			APIKey: openaiConfig.APIKey,
			Model:  "gpt-3.5-turbo",
		})
		log.Println("✅ OpenAI LLM initialized")
	} else {
		log.Println("⚠️  OpenAI API key not found, using mock responses")
		llm = nil
	}

	registry := tools.NewRegistry()

	log.Println("🛠️  Registering tools...")

	httpTool := tools.NewHTTPTool()
	if err := registry.Register(httpTool); err != nil {
		log.Printf("❌ Failed to register HTTP tool: %v", err)
	} else {
		log.Println("✅ Registered HTTP tool")
	}

	shellTool := tools.NewShellTool([]string{"echo", "ls", "pwd", "date"})
	if err := registry.Register(shellTool); err != nil {
		log.Printf("❌ Failed to register Shell tool: %v", err)
	} else {
		log.Println("✅ Registered Shell tool")
	}

	fileTool := tools.NewFileTool("./")
	if err := registry.Register(fileTool); err != nil {
		log.Printf("❌ Failed to register File tool: %v", err)
	} else {
		log.Println("✅ Registered File tool")
	}

	jsonTool := tools.NewJSONTool()
	if err := registry.Register(jsonTool); err != nil {
		log.Printf("❌ Failed to register JSON tool: %v", err)
	} else {
		log.Println("✅ Registered JSON tool")
	}

	tracerProvider := tracing.NewInMemoryProvider(tracing.DefaultConfig())
	defer tracerProvider.Shutdown(ctx)

	if llm != nil {
		log.Println("\n🎯 Testing LLM-driven function calling...")

		orchestrator := tools.NewOrchestrator(registry, llm, tracerProvider)

		testRequests := []string{
			"Make a GET request to https://httpbin.org/json",
			"Run the command 'echo Hello World'",
			"Create a file called test.txt with content 'Hello from KKGoChain'",
			"Parse this JSON: {\"name\": \"test\", \"value\": 42}",
		}

		config := tools.DefaultOrchestratorConfig()
		config.EnableSummary = true

		for i, request := range testRequests {
			log.Printf("\n📝 Request %d: %s", i+1, request)

			result, err := orchestrator.Execute(ctx, request, config)
			if err != nil {
				log.Printf("❌ Execution failed: %v", err)
				continue
			}

			log.Printf("🎯 Selection confidence: %.2f", result.Selection.Confidence)
			log.Printf("🔧 Tools executed: %v", result.ExecutedTools)
			log.Printf("✅ Success: %t", result.Success)
			log.Printf("⏱️  Duration: %v", result.Duration)

			if result.Summary != "" {
				log.Printf("📋 Summary: %s", result.Summary)
			}

			for j, execution := range result.Executions {
				status := "✅"
				if !execution.Success {
					status = "❌"
				}
				log.Printf("   %s Tool %d (%s): %v", status, j+1, execution.Name, execution.Result)
				if execution.Error != "" {
					log.Printf("      Error: %s", execution.Error)
				}
			}
		}
	}

	log.Println("\n🔍 Testing tool selector...")

	if llm != nil {
		selector := tools.NewToolSelector(registry, llm)

		testSelections := []string{
			"I need to fetch data from an API endpoint",
			"Execute a shell command to list files",
			"Save some data to a file",
			"Process JSON data",
		}

		for i, request := range testSelections {
			log.Printf("\n🎯 Selection %d: %s", i+1, request)

			selection, err := selector.SelectTools(ctx, request)
			if err != nil {
				log.Printf("❌ Selection failed: %v", err)
				continue
			}

			log.Printf("📊 Overall confidence: %.2f", selection.Confidence)
			log.Printf("📋 Execution plan: %s", selection.ExecutionPlan)

			for j, rec := range selection.Recommendations {
				log.Printf("   🛠️  Tool %d: %s (confidence: %.2f, order: %d)",
					j+1, rec.Name, rec.Confidence, rec.Order)
				log.Printf("      Reasoning: %s", rec.Reasoning)

				if len(rec.Parameters) > 0 {
					params, _ := json.MarshalIndent(rec.Parameters, "      ", "  ")
					log.Printf("      Parameters: %s", string(params))
				}
			}
		}
	}

	log.Println("\n🧪 Testing direct function calling...")

	if llm != nil {
		executor := tools.NewFunctionCallExecutor(registry, llm)

		directRequests := []string{
			"Get the current date using shell command",
			"Make a request to https://httpbin.org/get",
			"List available tools",
		}

		for i, request := range directRequests {
			log.Printf("\n⚡ Direct call %d: %s", i+1, request)

			responses, err := executor.SelectAndExecuteTools(ctx, request)
			if err != nil {
				log.Printf("❌ Direct execution failed: %v", err)
				continue
			}

			for j, response := range responses {
				status := "✅"
				if !response.Success {
					status = "❌"
				}
				log.Printf("   %s Response %d (%s): %v", status, j+1, response.Name, response.Result)
				if response.Error != "" {
					log.Printf("      Error: %s", response.Error)
				}
			}
		}
	}

	log.Println("\n📊 Available tools summary:")
	availableTools := registry.List()
	for i, toolDef := range availableTools {
		log.Printf("   %d. %s: %s", i+1, toolDef.Name, toolDef.Description)

		if len(toolDef.Parameters) > 0 {
			log.Printf("      Parameters: %d", len(toolDef.Parameters))
			for _, param := range toolDef.Parameters {
				required := ""
				if param.Required {
					required = " (required)"
				}
				log.Printf("        - %s (%s)%s: %s", param.Name, param.Type, required, param.Description)
			}
		}
	}

	log.Println("\n🎉 Function calling example completed!")
	log.Println("💡 Key features demonstrated:")
	log.Println("   • LLM-driven tool selection and orchestration")
	log.Println("   • Intelligent parameter extraction from natural language")
	log.Println("   • Confidence scoring and execution planning")
	log.Println("   • Automatic retry and error handling")
	log.Println("   • Comprehensive execution summaries")
	log.Println("   • Distributed tracing integration")
}
