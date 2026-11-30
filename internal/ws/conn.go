package ws

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/google/uuid"

	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type Client struct {
	UserID uuid.UUID
	RoomID string

	mu   sync.Mutex
	conn *websocket.Conn
	ctx  context.Context
}

func (c *Client) Send(typ string, payload any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, c.conn, map[string]any{
		"type":    typ,
		"payload": payload,
	})
}

type Handler struct {
	Hub    *Hub
	Store  *store.Store
	Engine *game.Engine
	Secret string
	Origin []string
	limit  *limiter
}

func originPatterns(origin string) []string {
	if origin == "" || origin == "*" {
		return []string{"*"}
	}
	if u, err := url.Parse(origin); err == nil && u.Host != "" {
		return []string{u.Host}
	}
	return []string{origin}
}

func NewHandler(hub *Hub, st *store.Store, eng *game.Engine, secret string, origin string) *Handler {
	return &Handler{
		Hub:    hub,
		Store:  st,
		Engine: eng,
		Secret: secret,
		Origin: originPatterns(origin),
		limit:  newLimiter(),
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, `{"error":{"code":"unauthorized","message":"token required"}}`, http.StatusUnauthorized)
		return
	}
	claims, err := auth.Parse(h.Secret, token)
	if err != nil {
		http.Error(w, `{"error":{"code":"unauthorized","message":"invalid token"}}`, http.StatusUnauthorized)
		return
	}
	opts := &websocket.AcceptOptions{OriginPatterns: h.Origin}
	conn, err := websocket.Accept(w, r, opts)
	if err != nil {
		return
	}
	ctx := r.Context()
	client := &Client{UserID: claims.UserID, conn: conn, ctx: ctx}
	if old := h.Hub.Register(client); old != nil {
		old.mu.Lock()
		if old.conn != nil {
			_ = old.conn.Close(websocket.StatusNormalClosure, "replaced")
		}
		old.mu.Unlock()
	}
	defer func() {
		h.Hub.Unregister(client)
		_ = conn.Close(websocket.StatusNormalClosure, "")
	}()

	wal, err := h.Store.GetWallet(ctx, claims.UserID)
	bal := int64(0)
	if err == nil {
		bal = wal.Balance
	}
	_ = client.Send("hello", map[string]any{
		"user_id": claims.UserID,
		"balance": bal,
		"room_id": nil,
	})

	for {
		readCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		var env Envelope
		err := wsjson.Read(readCtx, conn, &env)
		cancel()
		if err != nil {
			return
		}
		if !h.limit.allow(client.UserID, time.Now()) {
			_ = client.Send("error", map[string]any{"code": "rate_limited"})
			continue
		}
		h.handle(ctx, client, env)
	}
}

func (h *Handler) handle(ctx context.Context, c *Client, env Envelope) {
	switch env.Type {
	case "ping":
		_ = c.Send("pong", map[string]any{})
	case "join":
		var p struct {
			RoomID string `json:"room_id"`
		}
		if err := json.Unmarshal(env.Payload, &p); err != nil || p.RoomID == "" {
			_ = c.Send("error", map[string]any{"code": "invalid_payload"})
			return
		}
		room, err := h.Store.GetRoom(ctx, p.RoomID)
		if err != nil || room.Status != "open" || room.Game == "slot" {
			_ = c.Send("error", map[string]any{"code": "room_closed"})
			return
		}
		h.Hub.Join(c, p.RoomID)
		st, err := h.Engine.Snapshot(p.RoomID)
		if err != nil {
			_ = c.Send("error", map[string]any{"code": "internal"})
			return
		}
		_ = c.Send("room_state", st)
	case "leave":
		h.Hub.Leave(c)
		_ = c.Send("room_state", map[string]any{"room_id": nil})
	case "bet":
		if c.RoomID == "" {
			_ = c.Send("bet_rejected", map[string]any{"code": game.ErrNotJoined.Code})
			return
		}
		var p struct {
			RoomID      string    `json:"room_id"`
			ClientBetID uuid.UUID `json:"client_bet_id"`
			Market      string    `json:"market"`
			Stake       int64     `json:"stake"`
		}
		if err := json.Unmarshal(env.Payload, &p); err != nil || p.ClientBetID == uuid.Nil {
			_ = c.Send("bet_rejected", map[string]any{"code": "invalid_payload"})
			return
		}
		if p.RoomID == "" {
			p.RoomID = c.RoomID
		}
		if p.RoomID != c.RoomID {
			_ = c.Send("bet_rejected", map[string]any{"code": game.ErrNotJoined.Code})
			return
		}
		bet, bal, err := h.Engine.PlaceBet(ctx, c.UserID, p.RoomID, p.ClientBetID, p.Market, p.Stake)
		if err != nil {
			code, ok := game.AsCode(err)
			if !ok {
				code = "internal"
				slog.Error("place bet", "err", err)
			}
			_ = c.Send("bet_rejected", map[string]any{"code": code, "client_bet_id": p.ClientBetID})
			return
		}
		_ = c.Send("bet_accepted", map[string]any{
			"bet":     bet,
			"balance": bal,
		})
	default:
		_ = c.Send("error", map[string]any{"code": "unknown_type"})
	}
}
