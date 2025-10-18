package websocket

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type DefaultServer struct {
	config      ServerConfig
	upgrader    websocket.Upgrader
	hub         Hub
	handler     ConnectionHandler
	server      *http.Server
	mux         *http.ServeMux
	mu          sync.RWMutex
	connections map[*DefaultConnection]bool
	stats       ServerStats
}

func NewServer(config ServerConfig) *DefaultServer {
	upgrader := websocket.Upgrader{
		ReadBufferSize:    config.ReadBufferSize,
		WriteBufferSize:   config.WriteBufferSize,
		HandshakeTimeout:  config.HandshakeTimeout,
		EnableCompression: config.EnableCompression,
		CheckOrigin: func(r *http.Request) bool {
			if !config.EnableCORS {
				return true
			}
			origin := r.Header.Get("Origin")
			for _, allowed := range config.AllowedOrigins {
				if allowed == "*" || allowed == origin {
					return true
				}
			}
			return false
		},
	}

	mux := http.NewServeMux()
	hub := NewDefaultHub()

	return &DefaultServer{
		config:      config,
		upgrader:    upgrader,
		hub:         hub,
		mux:         mux,
		connections: make(map[*DefaultConnection]bool),
		stats: ServerStats{
			StartedAt: time.Now(),
		},
	}
}

func (s *DefaultServer) Start(ctx context.Context, addr string) error {
	s.mux.HandleFunc("/ws", s.handleWebSocket)

	s.server = &http.Server{
		Addr:    addr,
		Handler: s.mux,
	}

	log.Printf("WebSocket server starting on %s", addr)

	go func() {
		<-ctx.Done()
		s.Stop(context.Background())
	}()

	if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}

	return nil
}

func (s *DefaultServer) Stop(ctx context.Context) error {
	log.Println("WebSocket server stopping...")

	s.mu.Lock()
	for conn := range s.connections {
		conn.Close()
	}
	s.mu.Unlock()

	if s.server != nil {
		return s.server.Shutdown(ctx)
	}

	return nil
}

func (s *DefaultServer) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}

	wsConn := NewDefaultConnection(conn, s.config)

	s.mu.Lock()
	s.connections[wsConn] = true
	s.stats.TotalConnections++
	s.stats.ActiveConnections = len(s.connections)
	s.mu.Unlock()

	s.hub.Register(wsConn)

	if s.handler != nil {
		if err := s.handler.OnConnect(wsConn); err != nil {
			log.Printf("Connection handler error: %v", err)
			wsConn.Close()
			return
		}
	}

	go s.handleConnection(wsConn)
}

func (s *DefaultServer) handleConnection(conn *DefaultConnection) {
	defer func() {
		s.mu.Lock()
		delete(s.connections, conn)
		s.stats.ActiveConnections = len(s.connections)
		s.mu.Unlock()

		s.hub.Unregister(conn)
		conn.Close()

		if s.handler != nil {
			s.handler.OnDisconnect(conn, nil)
		}
	}()

	conn.SetPingHandler(func(data string) error {
		return conn.conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(s.config.WriteTimeout))
	})

	conn.SetPongHandler(func(data string) error {
		conn.SetReadDeadline(time.Now().Add(s.config.PongTimeout))
		return nil
	})

	ticker := time.NewTicker(s.config.PingInterval)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-ticker.C:
				if err := conn.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(s.config.WriteTimeout)); err != nil {
					return
				}
			}
		}
	}()

	for {
		message, err := conn.Receive(context.Background())
		if err != nil {
			if s.handler != nil {
				s.handler.OnError(conn, err)
			}
			break
		}

		s.mu.Lock()
		s.stats.TotalMessages++
		s.mu.Unlock()

		if s.handler != nil {
			if err := s.handler.OnMessage(conn, message); err != nil {
				s.handler.OnError(conn, err)
				break
			}
		}
	}
}

func (s *DefaultServer) Broadcast(ctx context.Context, message *Message) error {
	return s.hub.Broadcast(ctx, message)
}

func (s *DefaultServer) GetConnections() []Connection {
	s.mu.RLock()
	defer s.mu.RUnlock()

	connections := make([]Connection, 0, len(s.connections))
	for conn := range s.connections {
		connections = append(connections, conn)
	}

	return connections
}

func (s *DefaultServer) GetConnectionCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.connections)
}

func (s *DefaultServer) SetHandler(handler ConnectionHandler) {
	s.handler = handler
}

func (s *DefaultServer) HandleHTTP(pattern string, handler http.Handler) {
	s.mux.Handle(pattern, handler)
}

type DefaultConnection struct {
	conn   *websocket.Conn
	config ServerConfig
	mu     sync.Mutex
	stats  ConnectionStats
}

func NewDefaultConnection(conn *websocket.Conn, config ServerConfig) *DefaultConnection {
	return &DefaultConnection{
		conn:   conn,
		config: config,
		stats: ConnectionStats{
			ConnectedAt: time.Now(),
			RemoteAddr:  conn.RemoteAddr().String(),
		},
	}
}

func (c *DefaultConnection) Send(ctx context.Context, message *Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.conn.SetWriteDeadline(time.Now().Add(c.config.WriteTimeout))

	var err error
	switch message.Type {
	case MessageTypeText:
		data := message.Text
		if data == "" && len(message.Data) > 0 {
			data = string(message.Data)
		}
		err = c.conn.WriteMessage(websocket.TextMessage, []byte(data))
	case MessageTypeBinary:
		err = c.conn.WriteMessage(websocket.BinaryMessage, message.Data)
	case MessageTypeClose:
		err = c.conn.WriteMessage(websocket.CloseMessage, message.Data)
	case MessageTypeLLMToken, MessageTypeLLMComplete, MessageTypeStatus, MessageTypeHeartbeat:
		jsonData, jsonErr := json.Marshal(message)
		if jsonErr != nil {
			return jsonErr
		}
		err = c.conn.WriteMessage(websocket.TextMessage, jsonData)
	default:
		jsonData, jsonErr := json.Marshal(message)
		if jsonErr != nil {
			return jsonErr
		}
		err = c.conn.WriteMessage(websocket.TextMessage, jsonData)
	}

	if err == nil {
		c.stats.MessagesSent++
		c.stats.LastMessageAt = time.Now()
	}

	return err
}

func (c *DefaultConnection) Receive(ctx context.Context) (*Message, error) {
	c.conn.SetReadDeadline(time.Now().Add(c.config.ReadTimeout))
	c.conn.SetReadLimit(c.config.MaxMessageSize)

	messageType, data, err := c.conn.ReadMessage()
	if err != nil {
		return nil, err
	}

	c.stats.MessagesReceived++
	c.stats.BytesReceived += int64(len(data))
	c.stats.LastMessageAt = time.Now()

	message := &Message{
		Timestamp: time.Now(),
		Data:      data,
	}

	switch messageType {
	case websocket.TextMessage:
		message.Type = MessageTypeText
		message.Text = string(data)

		var jsonMessage Message
		if json.Unmarshal(data, &jsonMessage) == nil {
			message = &jsonMessage
			message.Timestamp = time.Now()
		}
	case websocket.BinaryMessage:
		message.Type = MessageTypeBinary
	case websocket.CloseMessage:
		message.Type = MessageTypeClose
	case websocket.PingMessage:
		message.Type = MessageTypePing
	case websocket.PongMessage:
		message.Type = MessageTypePong
	}

	return message, nil
}

func (c *DefaultConnection) Close() error {
	return c.conn.Close()
}

func (c *DefaultConnection) RemoteAddr() string {
	return c.conn.RemoteAddr().String()
}

func (c *DefaultConnection) LocalAddr() string {
	return c.conn.LocalAddr().String()
}

func (c *DefaultConnection) IsAlive() bool {
	return c.conn != nil
}

func (c *DefaultConnection) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

func (c *DefaultConnection) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}

func (c *DefaultConnection) SetPingHandler(handler func(data string) error) {
	c.conn.SetPingHandler(handler)
}

func (c *DefaultConnection) SetPongHandler(handler func(data string) error) {
	c.conn.SetPongHandler(handler)
}

func (c *DefaultConnection) GetStats() ConnectionStats {
	return c.stats
}
