package websocket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type mockLLM struct {
	model    string
	provider string
}

func (m *mockLLM) Generate(ctx context.Context, prompt string, opts ...llms.Option) (llms.Response, error) {
	return llms.Response{
		Text: "Mock response for: " + prompt,
		TokensUsed: llms.TokenUsage{
			PromptTokens:     10,
			CompletionTokens: 20,
			TotalTokens:      30,
		},
		Model:        m.model,
		Provider:     m.provider,
		FinishReason: "stop",
	}, nil
}

func (m *mockLLM) Stream(ctx context.Context, prompt string, opts ...llms.Option) (<-chan llms.Token, error) {
	ch := make(chan llms.Token, 3)

	go func() {
		defer close(ch)

		tokens := []string{"Hello", " World", "!"}
		for i, token := range tokens {
			select {
			case ch <- llms.Token{
				Text:       token,
				IsComplete: i == len(tokens)-1,
				FinishReason: func() string {
					if i == len(tokens)-1 {
						return "stop"
					}
					return ""
				}(),
			}:
			case <-ctx.Done():
				return
			case <-time.After(100 * time.Millisecond):
				return
			}
		}
	}()

	return ch, nil
}

func (m *mockLLM) Close() error {
	return nil
}

func (m *mockLLM) GetModel() string {
	return m.model
}

func (m *mockLLM) GetProvider() string {
	return m.provider
}

func TestDefaultServerConfig(t *testing.T) {
	config := DefaultServerConfig()

	if config.ReadBufferSize != 4096 {
		t.Errorf("Expected ReadBufferSize 4096, got %d", config.ReadBufferSize)
	}
	if config.WriteBufferSize != 4096 {
		t.Errorf("Expected WriteBufferSize 4096, got %d", config.WriteBufferSize)
	}
	if config.HandshakeTimeout != 10*time.Second {
		t.Errorf("Expected HandshakeTimeout 10s, got %v", config.HandshakeTimeout)
	}
	if !config.EnableCompression {
		t.Error("Expected EnableCompression to be true")
	}
	if !config.EnableCORS {
		t.Error("Expected EnableCORS to be true")
	}
}

func TestDefaultClientConfig(t *testing.T) {
	config := DefaultClientConfig()

	if config.HandshakeTimeout != 10*time.Second {
		t.Errorf("Expected HandshakeTimeout 10s, got %v", config.HandshakeTimeout)
	}
	if config.MaxMessageSize != 1024*1024 {
		t.Errorf("Expected MaxMessageSize 1MB, got %d", config.MaxMessageSize)
	}
	if !config.EnableCompression {
		t.Error("Expected EnableCompression to be true")
	}
}

func TestNewServer(t *testing.T) {
	config := DefaultServerConfig()
	server := NewServer(config)

	if server == nil {
		t.Fatal("Expected non-nil server")
	}
	if server.config.ReadBufferSize != config.ReadBufferSize {
		t.Error("Config not properly set")
	}
}

func TestNewClient(t *testing.T) {
	config := DefaultClientConfig()
	client := NewClient(config)

	if client == nil {
		t.Fatal("Expected non-nil client")
	}
	if client.config.HandshakeTimeout != config.HandshakeTimeout {
		t.Error("Config not properly set")
	}
}

func TestHub(t *testing.T) {
	hub := NewDefaultHub()
	defer hub.Close()

	if hub == nil {
		t.Fatal("Expected non-nil hub")
	}

	stats := hub.GetStats()
	if stats.ActiveConnections != 0 {
		t.Errorf("Expected 0 active connections, got %d", stats.ActiveConnections)
	}
}

func TestRoom(t *testing.T) {
	room := NewRoom("test-room")

	if room == nil {
		t.Fatal("Expected non-nil room")
	}

	if room.GetConnectionCount() != 0 {
		t.Errorf("Expected 0 connections, got %d", room.GetConnectionCount())
	}

	connections := room.GetConnections()
	if len(connections) != 0 {
		t.Errorf("Expected 0 connections, got %d", len(connections))
	}
}

func TestRoomManager(t *testing.T) {
	rm := NewRoomManager()

	if rm == nil {
		t.Fatal("Expected non-nil room manager")
	}

	if rm.GetRoomCount() != 0 {
		t.Errorf("Expected 0 rooms, got %d", rm.GetRoomCount())
	}

	room, err := rm.CreateRoom("test")
	if err != nil {
		t.Errorf("Failed to create room: %v", err)
	}
	if room == nil {
		t.Error("Expected non-nil room")
	}

	if rm.GetRoomCount() != 1 {
		t.Errorf("Expected 1 room, got %d", rm.GetRoomCount())
	}

	_, exists := rm.GetRoom("test")
	if !exists {
		t.Error("Room should exist")
	}

	_, exists = rm.GetRoom("nonexistent")
	if exists {
		t.Error("Room should not exist")
	}

	rooms := rm.ListRooms()
	if len(rooms) != 1 || rooms[0] != "test" {
		t.Errorf("Expected [test], got %v", rooms)
	}

	err = rm.DeleteRoom("test")
	if err != nil {
		t.Errorf("Failed to delete room: %v", err)
	}

	if rm.GetRoomCount() != 0 {
		t.Errorf("Expected 0 rooms after deletion, got %d", rm.GetRoomCount())
	}
}

func TestStreamingLLMHandler(t *testing.T) {
	llm := &mockLLM{
		model:    "test-model",
		provider: "test-provider",
	}

	handler := NewStreamingLLMHandler(llm, nil)

	if handler == nil {
		t.Fatal("Expected non-nil handler")
	}
	if handler.llm != llm {
		t.Error("LLM not properly set")
	}
}

func TestChatHandler(t *testing.T) {
	llm := &mockLLM{
		model:    "test-model",
		provider: "test-provider",
	}

	handler := NewChatHandler(llm, nil)

	if handler == nil {
		t.Fatal("Expected non-nil chat handler")
	}
	if handler.streamingHandler == nil {
		t.Error("Streaming handler not properly set")
	}
	if handler.rooms == nil {
		t.Error("Room manager not properly set")
	}
}

func TestMessage(t *testing.T) {
	message := &Message{
		Type:      MessageTypeText,
		Text:      "Hello World",
		Timestamp: time.Now(),
		ID:        "test-id",
	}

	if message.Type != MessageTypeText {
		t.Errorf("Expected MessageTypeText, got %d", message.Type)
	}
	if message.Text != "Hello World" {
		t.Errorf("Expected 'Hello World', got %s", message.Text)
	}
	if message.ID != "test-id" {
		t.Errorf("Expected 'test-id', got %s", message.ID)
	}
}

func TestWebSocketErrors(t *testing.T) {
	tests := []struct {
		name string
		err  *WebSocketError
	}{
		{"NotConnected", ErrNotConnected},
		{"InvalidMessage", ErrInvalidMessage},
		{"ConnectionClosed", ErrConnectionClosed},
		{"HubNotRunning", ErrHubNotRunning},
		{"RegistrationTimeout", ErrRegistrationTimeout},
		{"UnregistrationTimeout", ErrUnregistrationTimeout},
		{"BroadcastTimeout", ErrBroadcastTimeout},
		{"GroupNotFound", ErrGroupNotFound},
		{"ConnectionNotFound", ErrConnectionNotFound},
		{"RoomClosed", ErrRoomClosed},
		{"RoomExists", ErrRoomExists},
		{"RoomNotFound", ErrRoomNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err.Error() == "" {
				t.Error("Error message should not be empty")
			}
			if tt.err.Code == "" {
				t.Error("Error code should not be empty")
			}
		})
	}
}

func TestReconnectingClient(t *testing.T) {
	config := DefaultClientConfig()
	client := NewReconnectingClient(config, 3, time.Second)

	if client == nil {
		t.Fatal("Expected non-nil reconnecting client")
	}
	if client.maxRetries != 3 {
		t.Errorf("Expected maxRetries 3, got %d", client.maxRetries)
	}
	if client.retryInterval != time.Second {
		t.Errorf("Expected retryInterval 1s, got %v", client.retryInterval)
	}
	if !client.autoReconnect {
		t.Error("Expected autoReconnect to be true")
	}
}

func TestIntegrationServerClient(t *testing.T) {
	config := DefaultServerConfig()
	config.AllowedOrigins = []string{"*"}

	server := NewServer(config)

	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.handleWebSocket(w, r)
	}))
	defer testServer.Close()

	wsURL := "ws" + strings.TrimPrefix(testServer.URL, "http") + "/ws"

	clientConfig := DefaultClientConfig()
	client := NewClient(clientConfig)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := client.Connect(ctx, wsURL)
	if err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}
	defer client.Disconnect()

	message := &Message{
		Type:      MessageTypeText,
		Text:      "Hello Server",
		Timestamp: time.Now(),
	}

	err = conn.Send(ctx, message)
	if err != nil {
		t.Errorf("Failed to send message: %v", err)
	}

	time.Sleep(100 * time.Millisecond)

	if !client.IsConnected() {
		t.Error("Client should be connected")
	}
}

func TestConnectionStats(t *testing.T) {
	stats := ConnectionStats{
		ConnectedAt:      time.Now(),
		LastMessageAt:    time.Now(),
		MessagesSent:     10,
		MessagesReceived: 5,
		BytesSent:        1024,
		BytesReceived:    512,
		RemoteAddr:       "127.0.0.1:8080",
		UserAgent:        "test-agent",
	}

	if stats.MessagesSent != 10 {
		t.Errorf("Expected MessagesSent 10, got %d", stats.MessagesSent)
	}
	if stats.MessagesReceived != 5 {
		t.Errorf("Expected MessagesReceived 5, got %d", stats.MessagesReceived)
	}
	if stats.RemoteAddr != "127.0.0.1:8080" {
		t.Errorf("Expected RemoteAddr '127.0.0.1:8080', got %s", stats.RemoteAddr)
	}
}

func TestServerStats(t *testing.T) {
	stats := ServerStats{
		StartedAt:         time.Now(),
		TotalConnections:  100,
		ActiveConnections: 50,
		TotalMessages:     1000,
		TotalBytes:        1024 * 1024,
	}

	if stats.TotalConnections != 100 {
		t.Errorf("Expected TotalConnections 100, got %d", stats.TotalConnections)
	}
	if stats.ActiveConnections != 50 {
		t.Errorf("Expected ActiveConnections 50, got %d", stats.ActiveConnections)
	}
	if stats.TotalMessages != 1000 {
		t.Errorf("Expected TotalMessages 1000, got %d", stats.TotalMessages)
	}
}
