package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

func (s *Server) postTelegramAuth(w http.ResponseWriter, r *http.Request) {
	var body struct {
		InitData string `json:"initData"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "invalid json")
		return
	}
	tg, err := auth.VerifyInitData(body.InitData, s.Cfg.TelegramBotToken, time.Now(), s.Cfg.TelegramAuthMaxAge)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_initdata", err.Error())
		return
	}
	user, _, err := s.Store.UpsertTelegramUser(r.Context(), tg.ID, tg.DisplayName())
	if err != nil {
		writeErr(w, err)
		return
	}
	token, err := auth.Sign(s.Cfg.JWTSecret, user.ID, user.TelegramUserID, time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	wal, err := s.Store.GetWallet(r.Context(), user.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user":  publicUser(user, wal.Balance),
	})
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) {
	id, _ := UserIDFrom(r.Context())
	user, err := s.Store.GetUser(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	wal, err := s.Store.GetWallet(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publicUser(user, wal.Balance))
}

func (s *Server) getMyLedger(w http.ResponseWriter, r *http.Request) {
	id, _ := UserIDFrom(r.Context())
	s.writeLedger(w, r, id)
}

func (s *Server) writeLedger(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var cursor *uuid.UUID
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_cursor", "invalid cursor")
			return
		}
		cursor = &id
	}
	items, err := s.Store.ListLedger(r.Context(), userID, cursor, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	var next string
	if len(items) > 0 {
		next = items[len(items)-1].ID.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

func (s *Server) getRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := s.Store.ListOpenRooms(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rooms))
	for _, room := range rooms {
		st, err := s.Engine.Snapshot(room.ID)
		if err != nil {
			cfg := game.ParseRoomConfig(room.Config)
			out = append(out, map[string]any{
				"id":      room.ID,
				"game":    room.Game,
				"status":  room.Status,
				"min_bet": cfg.MinBet,
				"max_bet": cfg.MaxBet,
			})
			continue
		}
		out = append(out, map[string]any{
			"id":                room.ID,
			"game":              room.Game,
			"status":            room.Status,
			"phase":             st.Phase,
			"round_id":          st.RoundID,
			"seq":               st.Seq,
			"betting_closes_at": st.BettingClosesAt,
			"pots":              st.Pots,
			"markets":           st.Markets,
			"min_bet":           st.MinBet,
			"max_bet":           st.MaxBet,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": out})
}

func (s *Server) getRoomRounds(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rounds, err := s.Store.ListRounds(r.Context(), id, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rounds": rounds})
}

func (s *Server) postSlotSpin(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserIDFrom(r.Context())
	var body struct {
		ClientBetID uuid.UUID `json:"client_bet_id"`
		Stake       int64     `json:"stake"`
		Lines       int       `json:"lines"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "invalid json")
		return
	}
	if body.ClientBetID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "client_bet_id required")
		return
	}
	reply, err := s.Slot.Spin(r.Context(), uid, body.ClientBetID, body.Stake, body.Lines)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reply)
}

func publicUser(u store.User, balance int64) map[string]any {
	return map[string]any{
		"id":               u.ID,
		"telegram_user_id": u.TelegramUserID,
		"display_name":     u.DisplayName,
		"status":           u.Status,
		"balance":          balance,
		"created_at":       u.CreatedAt,
	}
}
