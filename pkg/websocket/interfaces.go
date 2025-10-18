package websocket

import (
	"context"
	"net/http"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
)

type MessageType int

const (
	MessageTypeText MessageType = iota
	MessageTypeBinary
	MessageTypeClose
	MessageTypePing
	MessageTypePong
	MessageTypeError
	MessageTypeLLMToken
	MessageTypeLLMComplete
	MessageTypeStatus
	MessageTypeHeartbeat
)

type Message struct {
	Type      MessageType            `json:"type"`
	Data      []byte                 `json:"data,omitempty"`
	Text      string                 `json:"text,omitempty"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	ID        string                 `json:"id,omitempty"`
}

type Connection interface {
	Send(ctx context.Context, message *Message) error
	Receive(ctx context.Context) (*Message, error)
	Close() error
	RemoteAddr() string
	LocalAddr() string
	IsAlive() bool
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
	SetPingHandler(handler func(data string) error)
	SetPongHandler(handler func(data string) error)
}

type ConnectionHandler interface {
	OnConnect(conn Connection) error
	OnMessage(conn Connection, message *Message) error
	OnDisconnect(conn Connection, err error)
	OnError(conn Connection, err error)
}

type Server interface {
	Start(ctx context.Context, addr string) error
	Stop(ctx context.Context) error
	Broadcast(ctx context.Context, message *Message) error
	GetConnections() []Connection
	GetConnectionCount() int
	SetHandler(handler ConnectionHandler)
	HandleHTTP(pattern string, handler http.Handler)
}

type Client interface {
	Connect(ctx context.Context, url string) (Connection, error)
	Disconnect() error
	Send(ctx context.Context, message *Message) error
	Receive(ctx context.Context) (*Message, error)
	SetHandler(handler ConnectionHandler)
}

type StreamingLLMHandler interface {
	HandleLLMStream(ctx context.Context, conn Connection, prompt string, opts ...llms.Option) error
	HandleMultiModalStream(ctx context.Context, conn Connection, messages interface{}, opts ...interface{}) error
}

type ServerConfig struct {
	ReadBufferSize    int           `json:"read_buffer_size" yaml:"read_buffer_size"`
	WriteBufferSize   int           `json:"write_buffer_size" yaml:"write_buffer_size"`
	HandshakeTimeout  time.Duration `json:"handshake_timeout" yaml:"handshake_timeout"`
	ReadTimeout       time.Duration `json:"read_timeout" yaml:"read_timeout"`
	WriteTimeout      time.Duration `json:"write_timeout" yaml:"write_timeout"`
	PingInterval      time.Duration `json:"ping_interval" yaml:"ping_interval"`
	PongTimeout       time.Duration `json:"pong_timeout" yaml:"pong_timeout"`
	MaxMessageSize    int64         `json:"max_message_size" yaml:"max_message_size"`
	EnableCompression bool          `json:"enable_compression" yaml:"enable_compression"`
	AllowedOrigins    []string      `json:"allowed_origins" yaml:"allowed_origins"`
	EnableCORS        bool          `json:"enable_cors" yaml:"enable_cors"`
}

func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		ReadBufferSize:    4096,
		WriteBufferSize:   4096,
		HandshakeTimeout:  10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      10 * time.Second,
		PingInterval:      30 * time.Second,
		PongTimeout:       60 * time.Second,
		MaxMessageSize:    1024 * 1024, // 1MB
		EnableCompression: true,
		AllowedOrigins:    []string{"*"},
		EnableCORS:        true,
	}
}

type ClientConfig struct {
	HandshakeTimeout  time.Duration     `json:"handshake_timeout" yaml:"handshake_timeout"`
	ReadTimeout       time.Duration     `json:"read_timeout" yaml:"read_timeout"`
	WriteTimeout      time.Duration     `json:"write_timeout" yaml:"write_timeout"`
	PingInterval      time.Duration     `json:"ping_interval" yaml:"ping_interval"`
	PongTimeout       time.Duration     `json:"pong_timeout" yaml:"pong_timeout"`
	MaxMessageSize    int64             `json:"max_message_size" yaml:"max_message_size"`
	EnableCompression bool              `json:"enable_compression" yaml:"enable_compression"`
	Headers           map[string]string `json:"headers" yaml:"headers"`
	Subprotocols      []string          `json:"subprotocols" yaml:"subprotocols"`
}

func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		HandshakeTimeout:  10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      10 * time.Second,
		PingInterval:      30 * time.Second,
		PongTimeout:       60 * time.Second,
		MaxMessageSize:    1024 * 1024, // 1MB
		EnableCompression: true,
		Headers:           make(map[string]string),
		Subprotocols:      []string{},
	}
}

type ConnectionStats struct {
	ConnectedAt      time.Time `json:"connected_at"`
	LastMessageAt    time.Time `json:"last_message_at"`
	MessagesSent     int64     `json:"messages_sent"`
	MessagesReceived int64     `json:"messages_received"`
	BytesSent        int64     `json:"bytes_sent"`
	BytesReceived    int64     `json:"bytes_received"`
	RemoteAddr       string    `json:"remote_addr"`
	UserAgent        string    `json:"user_agent,omitempty"`
}

type ServerStats struct {
	StartedAt         time.Time `json:"started_at"`
	TotalConnections  int64     `json:"total_connections"`
	ActiveConnections int       `json:"active_connections"`
	TotalMessages     int64     `json:"total_messages"`
	TotalBytes        int64     `json:"total_bytes"`
}

type Hub interface {
	Register(conn Connection) error
	Unregister(conn Connection) error
	Broadcast(ctx context.Context, message *Message) error
	BroadcastToGroup(ctx context.Context, group string, message *Message) error
	AddToGroup(conn Connection, group string) error
	RemoveFromGroup(conn Connection, group string) error
	GetGroupConnections(group string) []Connection
	GetConnectionGroups(conn Connection) []string
	GetStats() ServerStats
}

type Room interface {
	Join(conn Connection) error
	Leave(conn Connection) error
	Broadcast(ctx context.Context, message *Message) error
	GetConnections() []Connection
	GetConnectionCount() int
	Close() error
}

type RoomManager interface {
	CreateRoom(id string) (Room, error)
	GetRoom(id string) (Room, bool)
	DeleteRoom(id string) error
	ListRooms() []string
	GetRoomCount() int
}
