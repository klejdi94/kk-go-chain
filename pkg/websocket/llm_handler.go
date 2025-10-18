package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/klejdi94/kk-go-chain/pkg/llms"
	"github.com/klejdi94/kk-go-chain/pkg/multimodal"
)

type DefaultStreamingLLMHandler struct {
	llm           llms.LLM
	multiModalLLM multimodal.MultiModalLLM
}

func NewStreamingLLMHandler(llm llms.LLM, multiModalLLM multimodal.MultiModalLLM) *DefaultStreamingLLMHandler {
	return &DefaultStreamingLLMHandler{
		llm:           llm,
		multiModalLLM: multiModalLLM,
	}
}

type LLMStreamRequest struct {
	Prompt    string                 `json:"prompt"`
	Options   map[string]interface{} `json:"options,omitempty"`
	RequestID string                 `json:"request_id,omitempty"`
	Model     string                 `json:"model,omitempty"`
}

type LLMStreamResponse struct {
	RequestID    string                 `json:"request_id,omitempty"`
	Token        string                 `json:"token,omitempty"`
	Complete     bool                   `json:"complete"`
	Error        string                 `json:"error,omitempty"`
	TokensUsed   *llms.TokenUsage       `json:"tokens_used,omitempty"`
	Model        string                 `json:"model,omitempty"`
	Provider     string                 `json:"provider,omitempty"`
	Duration     time.Duration          `json:"duration,omitempty"`
	FinishReason string                 `json:"finish_reason,omitempty"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

type MultiModalStreamRequest struct {
	Messages  []*multimodal.MultiModalMessage `json:"messages"`
	Options   map[string]interface{}          `json:"options,omitempty"`
	RequestID string                          `json:"request_id,omitempty"`
	Model     string                          `json:"model,omitempty"`
}

type MultiModalStreamResponse struct {
	RequestID    string                     `json:"request_id,omitempty"`
	Text         string                     `json:"text,omitempty"`
	Contents     []*multimodal.MediaContent `json:"contents,omitempty"`
	Complete     bool                       `json:"complete"`
	Error        string                     `json:"error,omitempty"`
	TokensUsed   *multimodal.TokenUsage     `json:"tokens_used,omitempty"`
	Model        string                     `json:"model,omitempty"`
	Provider     string                     `json:"provider,omitempty"`
	Duration     time.Duration              `json:"duration,omitempty"`
	FinishReason string                     `json:"finish_reason,omitempty"`
	Metadata     map[string]interface{}     `json:"metadata,omitempty"`
}

func (h *DefaultStreamingLLMHandler) HandleLLMStream(ctx context.Context, conn Connection, prompt string, opts ...llms.Option) error {
	if h.llm == nil {
		errorMsg := &Message{
			Type: MessageTypeLLMComplete,
			Text: "",
			Metadata: map[string]interface{}{
				"response": LLMStreamResponse{
					RequestID: fmt.Sprintf("req_%d", time.Now().UnixNano()),
					Complete:  true,
					Error:     "LLM not configured",
					Duration:  0,
				},
			},
			Timestamp: time.Now(),
		}
		return conn.Send(ctx, errorMsg)
	}

	start := time.Now()
	requestID := fmt.Sprintf("req_%d", time.Now().UnixNano())

	log.Printf("Starting LLM stream for request %s", requestID)

	tokenChan, err := h.llm.Stream(ctx, prompt, opts...)
	if err != nil {
		errorMsg := &Message{
			Type: MessageTypeLLMComplete,
			Text: "",
			Metadata: map[string]interface{}{
				"response": LLMStreamResponse{
					RequestID: requestID,
					Complete:  true,
					Error:     err.Error(),
					Duration:  time.Since(start),
				},
			},
			Timestamp: time.Now(),
		}
		return conn.Send(ctx, errorMsg)
	}

	go func() {
		defer func() {
			duration := time.Since(start)
			completeMsg := &Message{
				Type: MessageTypeLLMComplete,
				Text: "",
				Metadata: map[string]interface{}{
					"response": LLMStreamResponse{
						RequestID:    requestID,
						Complete:     true,
						Model:        h.llm.GetModel(),
						Provider:     h.llm.GetProvider(),
						Duration:     duration,
						FinishReason: "stop",
					},
				},
				Timestamp: time.Now(),
			}

			if err := conn.Send(ctx, completeMsg); err != nil {
				log.Printf("Failed to send completion message: %v", err)
			}

			log.Printf("LLM stream completed for request %s in %v", requestID, duration)
		}()

		for {
			select {
			case token, ok := <-tokenChan:
				if !ok {
					return
				}

				response := LLMStreamResponse{
					RequestID: requestID,
					Token:     token.Text,
					Complete:  token.IsComplete,
					Model:     h.llm.GetModel(),
					Provider:  h.llm.GetProvider(),
				}

				if token.IsComplete {
					response.FinishReason = token.FinishReason
				}

				message := &Message{
					Type: MessageTypeLLMToken,
					Text: token.Text,
					Metadata: map[string]interface{}{
						"response": response,
					},
					Timestamp: time.Now(),
				}

				if err := conn.Send(ctx, message); err != nil {
					log.Printf("Failed to send token: %v", err)
					return
				}

				if token.IsComplete {
					return
				}

			case <-ctx.Done():
				log.Printf("LLM stream cancelled for request %s", requestID)
				return
			}
		}
	}()

	return nil
}

func (h *DefaultStreamingLLMHandler) HandleMultiModalStream(ctx context.Context, conn Connection, messages interface{}, opts ...interface{}) error {
	if h.multiModalLLM == nil {
		return fmt.Errorf("MultiModal LLM not configured")
	}

	start := time.Now()
	requestID := fmt.Sprintf("mm_req_%d", time.Now().UnixNano())

	log.Printf("Starting MultiModal LLM stream for request %s", requestID)

	multiModalMessages, ok := messages.([]*multimodal.MultiModalMessage)
	if !ok {
		return fmt.Errorf("invalid messages format")
	}

	multiModalOpts := make([]multimodal.MultiModalOption, 0, len(opts))
	for _, opt := range opts {
		if mmOpt, ok := opt.(multimodal.MultiModalOption); ok {
			multiModalOpts = append(multiModalOpts, mmOpt)
		}
	}

	tokenChan, err := h.multiModalLLM.StreamFromMultiModal(ctx, multiModalMessages, multiModalOpts...)
	if err != nil {
		errorMsg := &Message{
			Type: MessageTypeLLMComplete,
			Text: "",
			Metadata: map[string]interface{}{
				"response": MultiModalStreamResponse{
					RequestID: requestID,
					Complete:  true,
					Error:     err.Error(),
					Duration:  time.Since(start),
				},
			},
			Timestamp: time.Now(),
		}
		return conn.Send(ctx, errorMsg)
	}

	go func() {
		defer func() {
			duration := time.Since(start)
			completeMsg := &Message{
				Type: MessageTypeLLMComplete,
				Text: "",
				Metadata: map[string]interface{}{
					"response": MultiModalStreamResponse{
						RequestID:    requestID,
						Complete:     true,
						Duration:     duration,
						FinishReason: "stop",
					},
				},
				Timestamp: time.Now(),
			}

			if err := conn.Send(ctx, completeMsg); err != nil {
				log.Printf("Failed to send completion message: %v", err)
			}

			log.Printf("MultiModal LLM stream completed for request %s in %v", requestID, duration)
		}()

		for {
			select {
			case token, ok := <-tokenChan:
				if !ok {
					return
				}

				response := MultiModalStreamResponse{
					RequestID: requestID,
					Text:      token.Text,
					Contents:  []*multimodal.MediaContent{token.Content},
					Complete:  token.IsComplete,
				}

				if token.IsComplete {
					response.FinishReason = token.FinishReason
				}

				message := &Message{
					Type: MessageTypeLLMToken,
					Text: token.Text,
					Metadata: map[string]interface{}{
						"response": response,
					},
					Timestamp: time.Now(),
				}

				if err := conn.Send(ctx, message); err != nil {
					log.Printf("Failed to send multimodal token: %v", err)
					return
				}

				if token.IsComplete {
					return
				}

			case <-ctx.Done():
				log.Printf("MultiModal LLM stream cancelled for request %s", requestID)
				return
			}
		}
	}()

	return nil
}

type ChatHandler struct {
	streamingHandler *DefaultStreamingLLMHandler
	rooms            RoomManager
}

func NewChatHandler(llm llms.LLM, multiModalLLM multimodal.MultiModalLLM) *ChatHandler {
	return &ChatHandler{
		streamingHandler: NewStreamingLLMHandler(llm, multiModalLLM),
		rooms:            NewRoomManager(),
	}
}

func (c *ChatHandler) OnConnect(conn Connection) error {
	log.Printf("Chat client connected: %s", conn.RemoteAddr())

	welcomeMsg := &Message{
		Type: MessageTypeStatus,
		Text: "Connected to KKGoChain WebSocket server",
		Metadata: map[string]interface{}{
			"status":    "connected",
			"timestamp": time.Now(),
			"features": []string{
				"llm_streaming",
				"multimodal_streaming",
				"rooms",
				"broadcasting",
			},
		},
		Timestamp: time.Now(),
	}

	return conn.Send(context.Background(), welcomeMsg)
}

func (c *ChatHandler) OnMessage(conn Connection, message *Message) error {
	switch message.Type {
	case MessageTypeText:
		return c.handleTextMessage(conn, message)
	case MessageTypeLLMToken:
		return c.handleLLMRequest(conn, message)
	default:
		return c.handleGenericMessage(conn, message)
	}
}

func (c *ChatHandler) handleTextMessage(conn Connection, message *Message) error {
	var request LLMStreamRequest
	if err := json.Unmarshal([]byte(message.Text), &request); err == nil {
		return c.streamingHandler.HandleLLMStream(context.Background(), conn, request.Prompt)
	}

	var mmRequest MultiModalStreamRequest
	if err := json.Unmarshal([]byte(message.Text), &mmRequest); err == nil {
		return c.streamingHandler.HandleMultiModalStream(context.Background(), conn, mmRequest.Messages)
	}

	echoMsg := &Message{
		Type:      MessageTypeText,
		Text:      fmt.Sprintf("Echo: %s", message.Text),
		Timestamp: time.Now(),
	}

	return conn.Send(context.Background(), echoMsg)
}

func (c *ChatHandler) handleLLMRequest(conn Connection, message *Message) error {
	if message.Metadata == nil {
		return fmt.Errorf("missing metadata in LLM request")
	}

	requestData, ok := message.Metadata["request"]
	if !ok {
		return fmt.Errorf("missing request in metadata")
	}

	requestJSON, err := json.Marshal(requestData)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	var request LLMStreamRequest
	if err := json.Unmarshal(requestJSON, &request); err != nil {
		return fmt.Errorf("failed to unmarshal LLM request: %w", err)
	}

	return c.streamingHandler.HandleLLMStream(context.Background(), conn, request.Prompt)
}

func (c *ChatHandler) handleGenericMessage(conn Connection, message *Message) error {
	log.Printf("Received message type %d from %s", message.Type, conn.RemoteAddr())
	return nil
}

func (c *ChatHandler) OnDisconnect(conn Connection, err error) {
	if err != nil {
		log.Printf("Chat client disconnected with error: %s - %v", conn.RemoteAddr(), err)
	} else {
		log.Printf("Chat client disconnected: %s", conn.RemoteAddr())
	}
}

func (c *ChatHandler) OnError(conn Connection, err error) {
	log.Printf("Chat client error: %s - %v", conn.RemoteAddr(), err)

	errorMsg := &Message{
		Type: MessageTypeError,
		Text: err.Error(),
		Metadata: map[string]interface{}{
			"error":     true,
			"timestamp": time.Now(),
		},
		Timestamp: time.Now(),
	}

	conn.Send(context.Background(), errorMsg)
}
