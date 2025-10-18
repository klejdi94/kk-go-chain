package websocket

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type DefaultClient struct {
	config    ClientConfig
	conn      Connection
	handler   ConnectionHandler
	mu        sync.RWMutex
	connected bool
	url       string
	dialer    *websocket.Dialer
}

func NewClient(config ClientConfig) *DefaultClient {
	dialer := &websocket.Dialer{
		HandshakeTimeout:  config.HandshakeTimeout,
		ReadBufferSize:    4096,
		WriteBufferSize:   4096,
		EnableCompression: config.EnableCompression,
		Subprotocols:      config.Subprotocols,
	}

	return &DefaultClient{
		config: config,
		dialer: dialer,
	}
}

func (c *DefaultClient) Connect(ctx context.Context, wsURL string) (Connection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return c.conn, nil
	}

	u, err := url.Parse(wsURL)
	if err != nil {
		return nil, err
	}

	headers := http.Header{}
	for key, value := range c.config.Headers {
		headers.Set(key, value)
	}

	conn, _, err := c.dialer.DialContext(ctx, u.String(), headers)
	if err != nil {
		return nil, err
	}

	serverConfig := ServerConfig{
		ReadTimeout:    c.config.ReadTimeout,
		WriteTimeout:   c.config.WriteTimeout,
		MaxMessageSize: c.config.MaxMessageSize,
		PingInterval:   c.config.PingInterval,
		PongTimeout:    c.config.PongTimeout,
	}

	c.conn = NewDefaultConnection(conn, serverConfig)
	c.connected = true
	c.url = wsURL

	log.Printf("WebSocket client connected to %s", wsURL)

	if c.handler != nil {
		if err := c.handler.OnConnect(c.conn); err != nil {
			c.conn.Close()
			c.connected = false
			return nil, err
		}
	}

	go c.handleConnection()

	return c.conn, nil
}

func (c *DefaultClient) handleConnection() {
	defer func() {
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()

		if c.handler != nil {
			c.handler.OnDisconnect(c.conn, nil)
		}
	}()

	ticker := time.NewTicker(c.config.PingInterval)
	defer ticker.Stop()

	go func() {
		for {
			select {
			case <-ticker.C:
				if !c.connected {
					return
				}

				pingMsg := &Message{
					Type:      MessageTypePing,
					Timestamp: time.Now(),
				}

				if err := c.conn.Send(context.Background(), pingMsg); err != nil {
					log.Printf("Failed to send ping: %v", err)
					return
				}
			}
		}
	}()

	for c.connected {
		message, err := c.conn.Receive(context.Background())
		if err != nil {
			if c.handler != nil {
				c.handler.OnError(c.conn, err)
			}
			break
		}

		if c.handler != nil {
			if err := c.handler.OnMessage(c.conn, message); err != nil {
				c.handler.OnError(c.conn, err)
				break
			}
		}
	}
}

func (c *DefaultClient) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected || c.conn == nil {
		return nil
	}

	closeMsg := &Message{
		Type:      MessageTypeClose,
		Timestamp: time.Now(),
	}

	c.conn.Send(context.Background(), closeMsg)
	err := c.conn.Close()
	c.connected = false
	c.conn = nil

	log.Printf("WebSocket client disconnected from %s", c.url)
	return err
}

func (c *DefaultClient) Send(ctx context.Context, message *Message) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.connected || c.conn == nil {
		return ErrNotConnected
	}

	return c.conn.Send(ctx, message)
}

func (c *DefaultClient) Receive(ctx context.Context) (*Message, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.connected || c.conn == nil {
		return nil, ErrNotConnected
	}

	return c.conn.Receive(ctx)
}

func (c *DefaultClient) SetHandler(handler ConnectionHandler) {
	c.handler = handler
}

func (c *DefaultClient) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected
}

func (c *DefaultClient) GetURL() string {
	return c.url
}

type ReconnectingClient struct {
	*DefaultClient
	maxRetries    int
	retryInterval time.Duration
	autoReconnect bool
	ctx           context.Context
	cancel        context.CancelFunc
}

func NewReconnectingClient(config ClientConfig, maxRetries int, retryInterval time.Duration) *ReconnectingClient {
	return &ReconnectingClient{
		DefaultClient: NewClient(config),
		maxRetries:    maxRetries,
		retryInterval: retryInterval,
		autoReconnect: true,
	}
}

func (r *ReconnectingClient) Connect(ctx context.Context, wsURL string) (Connection, error) {
	r.ctx, r.cancel = context.WithCancel(ctx)

	conn, err := r.DefaultClient.Connect(ctx, wsURL)
	if err != nil {
		if r.autoReconnect {
			go r.reconnectLoop(wsURL)
		}
		return nil, err
	}

	go r.monitorConnection(wsURL)
	return conn, nil
}

func (r *ReconnectingClient) reconnectLoop(wsURL string) {
	retries := 0

	for retries < r.maxRetries && r.autoReconnect {
		select {
		case <-r.ctx.Done():
			return
		case <-time.After(r.retryInterval):
			log.Printf("Attempting to reconnect (%d/%d)...", retries+1, r.maxRetries)

			if _, err := r.DefaultClient.Connect(r.ctx, wsURL); err == nil {
				log.Println("Reconnected successfully")
				go r.monitorConnection(wsURL)
				return
			} else {
				log.Printf("Reconnection failed: %v", err)
			}

			retries++
		}
	}

	log.Printf("Max reconnection attempts reached (%d)", r.maxRetries)
}

func (r *ReconnectingClient) monitorConnection(wsURL string) {
	for r.autoReconnect {
		select {
		case <-r.ctx.Done():
			return
		case <-time.After(time.Second):
			if !r.IsConnected() {
				log.Println("Connection lost, starting reconnection...")
				go r.reconnectLoop(wsURL)
				return
			}
		}
	}
}

func (r *ReconnectingClient) Disconnect() error {
	r.autoReconnect = false
	if r.cancel != nil {
		r.cancel()
	}
	return r.DefaultClient.Disconnect()
}

var (
	ErrNotConnected     = &WebSocketError{Code: "NOT_CONNECTED", Message: "WebSocket not connected"}
	ErrInvalidMessage   = &WebSocketError{Code: "INVALID_MESSAGE", Message: "Invalid message format"}
	ErrConnectionClosed = &WebSocketError{Code: "CONNECTION_CLOSED", Message: "Connection closed"}
)

type WebSocketError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *WebSocketError) Error() string {
	return e.Message
}
