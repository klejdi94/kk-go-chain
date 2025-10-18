package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/config"
	"github.com/klejdi94/kk-go-chain/pkg/llms/openai"
	"github.com/klejdi94/kk-go-chain/pkg/websocket"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	log.Println("🌐 KKGoChain WebSocket Example")
	log.Println("=============================")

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
		log.Println("✅ OpenAI LLM initialized for streaming")
	} else {
		log.Println("⚠️  OpenAI API key not found, using mock LLM")
		llm = nil
	}

	log.Println("\n🚀 Starting WebSocket server...")

	serverConfig := websocket.DefaultServerConfig()
	serverConfig.AllowedOrigins = []string{"*"}
	server := websocket.NewServer(serverConfig)

	var chatHandler *websocket.ChatHandler
	if llm != nil {
		chatHandler = websocket.NewChatHandler(llm, nil)
	} else {
		chatHandler = websocket.NewChatHandler(nil, nil)
	}
	server.SetHandler(chatHandler)

	server.HandleHTTP("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(htmlClient))
	}))

	server.HandleHTTP("/health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		stats := map[string]interface{}{
			"status":      "healthy",
			"connections": server.GetConnectionCount(),
			"timestamp":   time.Now(),
		}
		json.NewEncoder(w).Encode(stats)
	}))

	go func() {
		log.Println("🌐 WebSocket server starting on :8080")
		log.Println("📱 Open http://localhost:8080 in your browser to test")
		log.Println("🔗 WebSocket endpoint: ws://localhost:8080/ws")
		log.Println("🏥 Health check: http://localhost:8080/health")

		if err := server.Start(ctx, ":8080"); err != nil {
			log.Printf("❌ Server error: %v", err)
		}
	}()

	time.Sleep(500 * time.Millisecond)

	log.Println("\n🧪 Testing WebSocket client...")

	clientConfig := websocket.DefaultClientConfig()
	client := websocket.NewClient(clientConfig)

	testHandler := &TestConnectionHandler{}
	client.SetHandler(testHandler)

	conn, err := client.Connect(ctx, "ws://localhost:8080/ws")
	if err != nil {
		log.Printf("❌ Failed to connect client: %v", err)
	} else {
		log.Println("✅ Test client connected")

		testMessages := []*websocket.Message{
			{
				Type:      websocket.MessageTypeText,
				Text:      "Hello WebSocket Server!",
				Timestamp: time.Now(),
			},
			{
				Type: websocket.MessageTypeLLMToken,
				Text: `{"prompt": "What is artificial intelligence?", "request_id": "test-1"}`,
				Metadata: map[string]interface{}{
					"request": websocket.LLMStreamRequest{
						Prompt:    "What is artificial intelligence?",
						RequestID: "test-1",
					},
				},
				Timestamp: time.Now(),
			},
		}

		for i, msg := range testMessages {
			log.Printf("📤 Sending test message %d: %s", i+1, msg.Text)
			if err := conn.Send(ctx, msg); err != nil {
				log.Printf("❌ Failed to send message %d: %v", i+1, err)
			}
			time.Sleep(time.Second)
		}

		time.Sleep(2 * time.Second)
		client.Disconnect()
	}

	log.Println("\n🧪 Testing reconnecting client...")

	reconnectingClient := websocket.NewReconnectingClient(clientConfig, 3, 2*time.Second)
	reconnectingClient.SetHandler(testHandler)

	_, err = reconnectingClient.Connect(ctx, "ws://localhost:8080/ws")
	if err != nil {
		log.Printf("❌ Failed to connect reconnecting client: %v", err)
	} else {
		log.Println("✅ Reconnecting client connected")

		time.Sleep(time.Second)
		reconnectingClient.Disconnect()
	}

	log.Println("\n📊 Server statistics:")
	log.Printf("   Active connections: %d", server.GetConnectionCount())

	log.Println("\n⏳ Server running... Press Ctrl+C to stop")

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Println("\n🛑 Shutting down server...")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := server.Stop(shutdownCtx); err != nil {
		log.Printf("❌ Server shutdown error: %v", err)
	} else {
		log.Println("✅ Server stopped gracefully")
	}

	log.Println("\n🎉 WebSocket example completed!")
	log.Println("💡 Key features demonstrated:")
	log.Println("   • WebSocket server with HTTP endpoints")
	log.Println("   • Real-time LLM streaming over WebSocket")
	log.Println("   • Client connection management")
	log.Println("   • Automatic reconnection handling")
	log.Println("   • Connection statistics and health checks")
	log.Println("   • Graceful shutdown")
}

type TestConnectionHandler struct{}

func (h *TestConnectionHandler) OnConnect(conn websocket.Connection) error {
	log.Printf("🔗 Test client connected to %s", conn.LocalAddr())
	return nil
}

func (h *TestConnectionHandler) OnMessage(conn websocket.Connection, message *websocket.Message) error {
	switch message.Type {
	case websocket.MessageTypeStatus:
		log.Printf("📋 Status message: %s", message.Text)
	case websocket.MessageTypeLLMToken:
		if message.Metadata != nil {
			if response, ok := message.Metadata["response"]; ok {
				responseJSON, _ := json.MarshalIndent(response, "", "  ")
				log.Printf("🤖 LLM Token: %s", string(responseJSON))
			}
		}
	case websocket.MessageTypeLLMComplete:
		log.Println("✅ LLM stream completed")
	case websocket.MessageTypeText:
		log.Printf("💬 Text message: %s", message.Text)
	default:
		log.Printf("📨 Received message type %d", message.Type)
	}
	return nil
}

func (h *TestConnectionHandler) OnDisconnect(conn websocket.Connection, err error) {
	if err != nil {
		log.Printf("🔌 Test client disconnected with error: %v", err)
	} else {
		log.Println("🔌 Test client disconnected")
	}
}

func (h *TestConnectionHandler) OnError(conn websocket.Connection, err error) {
	log.Printf("❌ Test client error: %v", err)
}

const htmlClient = `<!DOCTYPE html>
<html>
<head>
    <title>KKGoChain WebSocket Test</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background: #f5f5f5; }
        .container { max-width: 800px; margin: 0 auto; background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); }
        .header { text-align: center; color: #333; margin-bottom: 30px; }
        .status { padding: 10px; border-radius: 4px; margin: 10px 0; }
        .connected { background: #d4edda; color: #155724; border: 1px solid #c3e6cb; }
        .disconnected { background: #f8d7da; color: #721c24; border: 1px solid #f5c6cb; }
        .messages { height: 300px; overflow-y: auto; border: 1px solid #ddd; padding: 10px; margin: 10px 0; background: #fafafa; }
        .message { margin: 5px 0; padding: 5px; border-radius: 3px; }
        .message.sent { background: #e3f2fd; text-align: right; }
        .message.received { background: #f3e5f5; }
        .message.system { background: #fff3cd; color: #856404; }
        .controls { margin: 20px 0; }
        input[type="text"] { width: 70%; padding: 8px; border: 1px solid #ddd; border-radius: 4px; }
        button { padding: 8px 16px; margin: 0 5px; border: none; border-radius: 4px; cursor: pointer; }
        .btn-primary { background: #007bff; color: white; }
        .btn-success { background: #28a745; color: white; }
        .btn-danger { background: #dc3545; color: white; }
        .btn-secondary { background: #6c757d; color: white; }
        .stats { display: flex; justify-content: space-around; margin: 20px 0; }
        .stat { text-align: center; }
        .stat-value { font-size: 24px; font-weight: bold; color: #007bff; }
        .stat-label { font-size: 12px; color: #666; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>🌐 KKGoChain WebSocket Test Client</h1>
            <p>Real-time WebSocket communication with LLM streaming</p>
        </div>
        
        <div id="status" class="status disconnected">
            ❌ Disconnected
        </div>
        
        <div class="stats">
            <div class="stat">
                <div id="messageCount" class="stat-value">0</div>
                <div class="stat-label">Messages</div>
            </div>
            <div class="stat">
                <div id="connectionTime" class="stat-value">--</div>
                <div class="stat-label">Connected</div>
            </div>
        </div>
        
        <div id="messages" class="messages"></div>
        
        <div class="controls">
            <input type="text" id="messageInput" placeholder="Type a message or LLM prompt..." />
            <button class="btn-primary" onclick="sendMessage()">Send</button>
            <button class="btn-success" onclick="sendLLMRequest()">Ask LLM</button>
        </div>
        
        <div class="controls">
            <button class="btn-success" onclick="connect()">Connect</button>
            <button class="btn-danger" onclick="disconnect()">Disconnect</button>
            <button class="btn-secondary" onclick="clearMessages()">Clear</button>
        </div>
    </div>

    <script>
        let ws = null;
        let messageCount = 0;
        let connectTime = null;
        
        function updateStatus(connected) {
            const status = document.getElementById('status');
            if (connected) {
                status.className = 'status connected';
                status.innerHTML = '✅ Connected to KKGoChain WebSocket';
                connectTime = new Date();
                updateConnectionTime();
            } else {
                status.className = 'status disconnected';
                status.innerHTML = '❌ Disconnected';
                connectTime = null;
                document.getElementById('connectionTime').textContent = '--';
            }
        }
        
        function updateConnectionTime() {
            if (connectTime) {
                const elapsed = Math.floor((new Date() - connectTime) / 1000);
                document.getElementById('connectionTime').textContent = elapsed + 's';
            }
        }
        
        function addMessage(text, type = 'received') {
            const messages = document.getElementById('messages');
            const div = document.createElement('div');
            div.className = 'message ' + type;
            div.innerHTML = '<small>' + new Date().toLocaleTimeString() + '</small><br>' + text;
            messages.appendChild(div);
            messages.scrollTop = messages.scrollHeight;
            
            messageCount++;
            document.getElementById('messageCount').textContent = messageCount;
        }
        
        function connect() {
            if (ws && ws.readyState === WebSocket.OPEN) {
                return;
            }
            
            ws = new WebSocket('ws://localhost:8080/ws');
            
            ws.onopen = function() {
                updateStatus(true);
                addMessage('Connected to WebSocket server', 'system');
            };
            
            ws.onmessage = function(event) {
                try {
                    const data = JSON.parse(event.data);
                    if (data.type === 6) { // MessageTypeLLMToken
                        const response = data.metadata?.response;
                        if (response) {
                            addMessage('🤖 ' + (response.token || response.text || 'LLM Token'), 'received');
                        }
                    } else if (data.type === 7) { // MessageTypeLLMComplete
                        addMessage('✅ LLM stream completed', 'system');
                    } else if (data.type === 8) { // MessageTypeStatus
                        addMessage('📋 ' + data.text, 'system');
                    } else {
                        addMessage('📨 ' + (data.text || event.data), 'received');
                    }
                } catch (e) {
                    addMessage('📨 ' + event.data, 'received');
                }
            };
            
            ws.onclose = function() {
                updateStatus(false);
                addMessage('Connection closed', 'system');
            };
            
            ws.onerror = function(error) {
                addMessage('❌ Error: ' + error, 'system');
            };
        }
        
        function disconnect() {
            if (ws) {
                ws.close();
                ws = null;
            }
        }
        
        function sendMessage() {
            const input = document.getElementById('messageInput');
            const text = input.value.trim();
            if (!text || !ws || ws.readyState !== WebSocket.OPEN) {
                return;
            }
            
            const message = {
                type: 0, // MessageTypeText
                text: text,
                timestamp: new Date().toISOString()
            };
            
            ws.send(JSON.stringify(message));
            addMessage('💬 ' + text, 'sent');
            input.value = '';
        }
        
        function sendLLMRequest() {
            const input = document.getElementById('messageInput');
            const prompt = input.value.trim() || 'What is artificial intelligence?';
            if (!ws || ws.readyState !== WebSocket.OPEN) {
                return;
            }
            
            const request = {
                prompt: prompt,
                request_id: 'web_' + Date.now()
            };
            
            const message = {
                type: 6, // MessageTypeLLMToken
                text: JSON.stringify(request),
                metadata: { request: request },
                timestamp: new Date().toISOString()
            };
            
            ws.send(JSON.stringify(message));
            addMessage('🤖 Asking LLM: ' + prompt, 'sent');
            input.value = '';
        }
        
        function clearMessages() {
            document.getElementById('messages').innerHTML = '';
            messageCount = 0;
            document.getElementById('messageCount').textContent = '0';
        }
        
        document.getElementById('messageInput').addEventListener('keypress', function(e) {
            if (e.key === 'Enter') {
                sendMessage();
            }
        });
        
        setInterval(updateConnectionTime, 1000);
        
        // Auto-connect on page load
        connect();
    </script>
</body>
</html>`
