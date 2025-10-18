package websocket

import (
	"context"
	"log"
	"sync"
	"time"
)

type DefaultHub struct {
	connections map[Connection]bool
	groups      map[string]map[Connection]bool
	connGroups  map[Connection]map[string]bool
	register    chan Connection
	unregister  chan Connection
	broadcast   chan *Message
	mu          sync.RWMutex
	stats       ServerStats
	running     bool
	done        chan struct{}
}

func NewDefaultHub() *DefaultHub {
	hub := &DefaultHub{
		connections: make(map[Connection]bool),
		groups:      make(map[string]map[Connection]bool),
		connGroups:  make(map[Connection]map[string]bool),
		register:    make(chan Connection, 256),
		unregister:  make(chan Connection, 256),
		broadcast:   make(chan *Message, 1024),
		done:        make(chan struct{}),
		stats: ServerStats{
			StartedAt: time.Now(),
		},
	}

	go hub.run()
	return hub
}

func (h *DefaultHub) run() {
	h.running = true
	defer func() {
		h.running = false
		close(h.done)
	}()

	for {
		select {
		case conn := <-h.register:
			h.mu.Lock()
			h.connections[conn] = true
			h.connGroups[conn] = make(map[string]bool)
			h.stats.TotalConnections++
			h.stats.ActiveConnections = len(h.connections)
			h.mu.Unlock()

			log.Printf("Connection registered: %s (total: %d)", conn.RemoteAddr(), len(h.connections))

		case conn := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.connections[conn]; ok {
				delete(h.connections, conn)

				if groups, exists := h.connGroups[conn]; exists {
					for group := range groups {
						if groupConns, groupExists := h.groups[group]; groupExists {
							delete(groupConns, conn)
							if len(groupConns) == 0 {
								delete(h.groups, group)
							}
						}
					}
					delete(h.connGroups, conn)
				}

				h.stats.ActiveConnections = len(h.connections)
			}
			h.mu.Unlock()

			log.Printf("Connection unregistered: %s (total: %d)", conn.RemoteAddr(), len(h.connections))

		case message := <-h.broadcast:
			h.mu.RLock()
			for conn := range h.connections {
				select {
				case <-time.After(5 * time.Second):
					log.Printf("Broadcast timeout for connection: %s", conn.RemoteAddr())
				default:
					if err := conn.Send(context.Background(), message); err != nil {
						log.Printf("Broadcast failed to %s: %v", conn.RemoteAddr(), err)
						go func(c Connection) {
							h.unregister <- c
						}(conn)
					} else {
						h.stats.TotalMessages++
					}
				}
			}
			h.mu.RUnlock()

		case <-h.done:
			return
		}
	}
}

func (h *DefaultHub) Register(conn Connection) error {
	if !h.running {
		return ErrHubNotRunning
	}

	select {
	case h.register <- conn:
		return nil
	case <-time.After(5 * time.Second):
		return ErrRegistrationTimeout
	}
}

func (h *DefaultHub) Unregister(conn Connection) error {
	if !h.running {
		return ErrHubNotRunning
	}

	select {
	case h.unregister <- conn:
		return nil
	case <-time.After(5 * time.Second):
		return ErrUnregistrationTimeout
	}
}

func (h *DefaultHub) Broadcast(ctx context.Context, message *Message) error {
	if !h.running {
		return ErrHubNotRunning
	}

	select {
	case h.broadcast <- message:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Second):
		return ErrBroadcastTimeout
	}
}

func (h *DefaultHub) BroadcastToGroup(ctx context.Context, group string, message *Message) error {
	h.mu.RLock()
	groupConns, exists := h.groups[group]
	if !exists {
		h.mu.RUnlock()
		return ErrGroupNotFound
	}

	connections := make([]Connection, 0, len(groupConns))
	for conn := range groupConns {
		connections = append(connections, conn)
	}
	h.mu.RUnlock()

	for _, conn := range connections {
		if err := conn.Send(ctx, message); err != nil {
			log.Printf("Group broadcast failed to %s: %v", conn.RemoteAddr(), err)
		}
	}

	return nil
}

func (h *DefaultHub) AddToGroup(conn Connection, group string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, exists := h.connections[conn]; !exists {
		return ErrConnectionNotFound
	}

	if h.groups[group] == nil {
		h.groups[group] = make(map[Connection]bool)
	}

	h.groups[group][conn] = true
	h.connGroups[conn][group] = true

	log.Printf("Connection %s added to group %s", conn.RemoteAddr(), group)
	return nil
}

func (h *DefaultHub) RemoveFromGroup(conn Connection, group string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if groupConns, exists := h.groups[group]; exists {
		delete(groupConns, conn)
		if len(groupConns) == 0 {
			delete(h.groups, group)
		}
	}

	if connGroups, exists := h.connGroups[conn]; exists {
		delete(connGroups, group)
	}

	log.Printf("Connection %s removed from group %s", conn.RemoteAddr(), group)
	return nil
}

func (h *DefaultHub) GetGroupConnections(group string) []Connection {
	h.mu.RLock()
	defer h.mu.RUnlock()

	groupConns, exists := h.groups[group]
	if !exists {
		return []Connection{}
	}

	connections := make([]Connection, 0, len(groupConns))
	for conn := range groupConns {
		connections = append(connections, conn)
	}

	return connections
}

func (h *DefaultHub) GetConnectionGroups(conn Connection) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	connGroups, exists := h.connGroups[conn]
	if !exists {
		return []string{}
	}

	groups := make([]string, 0, len(connGroups))
	for group := range connGroups {
		groups = append(groups, group)
	}

	return groups
}

func (h *DefaultHub) GetStats() ServerStats {
	h.mu.RLock()
	defer h.mu.RUnlock()

	stats := h.stats
	stats.ActiveConnections = len(h.connections)
	return stats
}

func (h *DefaultHub) Close() error {
	if !h.running {
		return nil
	}

	h.mu.Lock()
	for conn := range h.connections {
		conn.Close()
	}
	h.mu.Unlock()

	close(h.register)
	close(h.unregister)
	close(h.broadcast)

	<-h.done
	return nil
}

type DefaultRoom struct {
	id          string
	connections map[Connection]bool
	mu          sync.RWMutex
	closed      bool
}

func NewRoom(id string) *DefaultRoom {
	return &DefaultRoom{
		id:          id,
		connections: make(map[Connection]bool),
	}
}

func (r *DefaultRoom) Join(conn Connection) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return ErrRoomClosed
	}

	r.connections[conn] = true
	log.Printf("Connection %s joined room %s", conn.RemoteAddr(), r.id)
	return nil
}

func (r *DefaultRoom) Leave(conn Connection) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.connections, conn)
	log.Printf("Connection %s left room %s", conn.RemoteAddr(), r.id)
	return nil
}

func (r *DefaultRoom) Broadcast(ctx context.Context, message *Message) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.closed {
		return ErrRoomClosed
	}

	for conn := range r.connections {
		if err := conn.Send(ctx, message); err != nil {
			log.Printf("Room broadcast failed to %s: %v", conn.RemoteAddr(), err)
		}
	}

	return nil
}

func (r *DefaultRoom) GetConnections() []Connection {
	r.mu.RLock()
	defer r.mu.RUnlock()

	connections := make([]Connection, 0, len(r.connections))
	for conn := range r.connections {
		connections = append(connections, conn)
	}

	return connections
}

func (r *DefaultRoom) GetConnectionCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.connections)
}

func (r *DefaultRoom) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.closed = true
	r.connections = make(map[Connection]bool)
	log.Printf("Room %s closed", r.id)
	return nil
}

type DefaultRoomManager struct {
	rooms map[string]Room
	mu    sync.RWMutex
}

func NewRoomManager() *DefaultRoomManager {
	return &DefaultRoomManager{
		rooms: make(map[string]Room),
	}
}

func (rm *DefaultRoomManager) CreateRoom(id string) (Room, error) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	if _, exists := rm.rooms[id]; exists {
		return nil, ErrRoomExists
	}

	room := NewRoom(id)
	rm.rooms[id] = room
	log.Printf("Room %s created", id)
	return room, nil
}

func (rm *DefaultRoomManager) GetRoom(id string) (Room, bool) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	room, exists := rm.rooms[id]
	return room, exists
}

func (rm *DefaultRoomManager) DeleteRoom(id string) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	room, exists := rm.rooms[id]
	if !exists {
		return ErrRoomNotFound
	}

	room.Close()
	delete(rm.rooms, id)
	log.Printf("Room %s deleted", id)
	return nil
}

func (rm *DefaultRoomManager) ListRooms() []string {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	rooms := make([]string, 0, len(rm.rooms))
	for id := range rm.rooms {
		rooms = append(rooms, id)
	}

	return rooms
}

func (rm *DefaultRoomManager) GetRoomCount() int {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	return len(rm.rooms)
}

var (
	ErrHubNotRunning         = &WebSocketError{Code: "HUB_NOT_RUNNING", Message: "Hub is not running"}
	ErrRegistrationTimeout   = &WebSocketError{Code: "REGISTRATION_TIMEOUT", Message: "Connection registration timeout"}
	ErrUnregistrationTimeout = &WebSocketError{Code: "UNREGISTRATION_TIMEOUT", Message: "Connection unregistration timeout"}
	ErrBroadcastTimeout      = &WebSocketError{Code: "BROADCAST_TIMEOUT", Message: "Broadcast timeout"}
	ErrGroupNotFound         = &WebSocketError{Code: "GROUP_NOT_FOUND", Message: "Group not found"}
	ErrConnectionNotFound    = &WebSocketError{Code: "CONNECTION_NOT_FOUND", Message: "Connection not found"}
	ErrRoomClosed            = &WebSocketError{Code: "ROOM_CLOSED", Message: "Room is closed"}
	ErrRoomExists            = &WebSocketError{Code: "ROOM_EXISTS", Message: "Room already exists"}
	ErrRoomNotFound          = &WebSocketError{Code: "ROOM_NOT_FOUND", Message: "Room not found"}
)
