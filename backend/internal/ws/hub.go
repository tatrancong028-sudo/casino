package ws

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]*Client
	rooms   map[string]map[uuid.UUID]*Client
	rdb     *redis.Client
}

func NewHub(rdb *redis.Client) *Hub {
	return &Hub{
		clients: map[uuid.UUID]*Client{},
		rooms:   map[string]map[uuid.UUID]*Client{},
		rdb:     rdb,
	}
}

func (h *Hub) Register(c *Client) *Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	old := h.clients[c.UserID]
	if old != nil && old != c {
		h.detachLocked(old)
	}
	h.clients[c.UserID] = c
	return old
}

func (h *Hub) Unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur := h.clients[c.UserID]; cur == c {
		h.detachLocked(c)
		delete(h.clients, c.UserID)
	}
}

func (h *Hub) detachLocked(c *Client) {
	if c.RoomID != "" {
		if m := h.rooms[c.RoomID]; m != nil {
			delete(m, c.UserID)
			if len(m) == 0 {
				delete(h.rooms, c.RoomID)
			}
		}
		h.presenceLeave(c.RoomID, c.UserID)
		c.RoomID = ""
	}
}

func (h *Hub) Join(c *Client, roomID string) (left string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c.RoomID == roomID {
		return ""
	}
	if c.RoomID != "" {
		left = c.RoomID
		if m := h.rooms[c.RoomID]; m != nil {
			delete(m, c.UserID)
			if len(m) == 0 {
				delete(h.rooms, c.RoomID)
			}
		}
		h.presenceLeave(c.RoomID, c.UserID)
	}
	c.RoomID = roomID
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = map[uuid.UUID]*Client{}
	}
	h.rooms[roomID][c.UserID] = c
	h.presenceJoin(roomID, c.UserID)
	return left
}

func (h *Hub) Leave(c *Client) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	room := c.RoomID
	h.detachLocked(c)
	return room
}

func (h *Hub) RoomOf(userID uuid.UUID) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c := h.clients[userID]; c != nil {
		return c.RoomID
	}
	return ""
}

func (h *Hub) Members(roomID string) []uuid.UUID {
	h.mu.RLock()
	defer h.mu.RUnlock()
	m := h.rooms[roomID]
	out := make([]uuid.UUID, 0, len(m))
	for id := range m {
		out = append(out, id)
	}
	return out
}

func (h *Hub) Broadcast(roomID, typ string, payload any) {
	h.mu.RLock()
	members := h.rooms[roomID]
	list := make([]*Client, 0, len(members))
	for _, c := range members {
		list = append(list, c)
	}
	h.mu.RUnlock()
	for _, c := range list {
		_ = c.Send(typ, payload)
	}
}

func (h *Hub) Send(userID uuid.UUID, typ string, payload any) {
	h.mu.RLock()
	c := h.clients[userID]
	h.mu.RUnlock()
	if c != nil {
		_ = c.Send(typ, payload)
	}
}

func (h *Hub) presenceJoin(roomID string, userID uuid.UUID) {
	if h.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	key := "room:" + roomID + ":presence"
	if err := h.rdb.SAdd(ctx, key, userID.String()).Err(); err != nil {
		slog.Warn("redis presence join", "err", err)
		return
	}
	_ = h.rdb.Expire(ctx, key, time.Minute).Err()
}

func (h *Hub) presenceLeave(roomID string, userID uuid.UUID) {
	if h.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = h.rdb.SRem(ctx, "room:"+roomID+":presence", userID.String()).Err()
}
