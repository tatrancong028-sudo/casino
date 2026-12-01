package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

func (s *Server) adminListRooms(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionRoomRead, nil) {
		return
	}
	rooms, err := s.Store.ListRooms(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rooms))
	for _, room := range rooms {
		item := map[string]any{
			"id":     room.ID,
			"game":   room.Game,
			"status": room.Status,
		}
		if s.Engine != nil {
			if st, err := s.Engine.Snapshot(room.ID); err == nil {
				item["phase"] = st.Phase
				item["round_id"] = st.RoundID
				item["seq"] = st.Seq
				item["betting_closes_at"] = st.BettingClosesAt
				item["pots"] = st.Pots
				item["markets"] = st.Markets
				item["min_bet"] = st.MinBet
				item["max_bet"] = st.MaxBet
			} else {
				cfg := game.ParseRoomConfig(room.Config)
				item["min_bet"] = cfg.MinBet
				item["max_bet"] = cfg.MaxBet
			}
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"rooms": out})
}

func (s *Server) adminListRoomRounds(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "id")
	if roomID == "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "room id required")
		return
	}
	if !s.authorize(w, r, abac.ActionRoomRead, abac.Resource{"room_id": roomID}) {
		return
	}
	if _, err := s.Store.GetRoom(r.Context(), roomID); err != nil {
		writeErr(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rounds, err := s.Store.ListRoundsAllPhases(r.Context(), roomID, limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rounds": rounds})
}

func (s *Server) adminVoidRound(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid round id")
		return
	}
	if !s.authorize(w, r, abac.ActionRoundVoid, abac.Resource{"round_id": id.String()}) {
		return
	}
	if s.Engine == nil {
		writeError(w, http.StatusInternalServerError, "internal", "engine unavailable")
		return
	}
	round, bets, err := s.Engine.VoidRound(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"round": round, "bets": bets})
}

func (s *Server) adminWalletStats(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionStatsRead, nil) {
		return
	}
	stats, err := s.Store.WalletStats(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) adminListAudit(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAuditRead, nil) {
		return
	}
	p := store.ListAdminAuditParams{
		Action: strings.TrimSpace(r.URL.Query().Get("action")),
	}
	if lim, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil {
		p.Limit = lim
	}
	if raw := r.URL.Query().Get("admin_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "invalid admin_id")
			return
		}
		p.AdminID = &id
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "invalid cursor")
			return
		}
		p.Cursor = &id
	}
	if raw := r.URL.Query().Get("since"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "invalid since")
			return
		}
		p.Since = &t
	}
	if raw := r.URL.Query().Get("until"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "invalid until")
			return
		}
		p.Until = &t
	}
	items, err := s.Store.ListAdminAudit(r.Context(), p)
	if err != nil {
		writeErr(w, err)
		return
	}
	limit := p.Limit
	if limit <= 0 {
		limit = 50
	}
	next := ""
	if len(items) >= limit {
		next = items[len(items)-1].ID.String()
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

func (s *Server) adminDisableAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid admin id")
		return
	}
	caller, _ := AdminFrom(r.Context())
	if caller.ID == id {
		writeError(w, http.StatusBadRequest, "invalid_body", "cannot disable yourself")
		return
	}
	admin, err := s.Store.UpdateAdminStatus(r.Context(), id, "disabled")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publicAdmin(admin))
}

func (s *Server) adminUpdateAdminAttrs(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid admin id")
		return
	}
	var body struct {
		Department string `json:"department"`
		Clearance  string `json:"clearance"`
		MaxAmount  *int64 `json:"max_amount"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "invalid json")
		return
	}
	attrs, err := normalizeStaffAttrs(body.Department, body.Clearance, body.MaxAmount)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}
	admin, err := s.Store.UpdateAdminAttrs(r.Context(), id, attrs)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publicAdmin(admin))
}

func (s *Server) adminResetAdminPassword(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid admin id")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_body", "password required")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	if err := s.Store.UpdateAdminPassword(r.Context(), id, hash); err != nil {
		writeErr(w, err)
		return
	}
	admin, err := s.Store.GetAdmin(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	admin.PasswordHash = ""
	writeJSON(w, http.StatusOK, publicAdmin(admin))
}

func normalizeStaffAttrs(department, clearance string, maxAmount *int64) (map[string]any, error) {
	department = strings.ToLower(strings.TrimSpace(department))
	clearance = strings.ToLower(strings.TrimSpace(clearance))
	switch department {
	case "ops", "finance", "support":
	default:
		return nil, errInvalid("department must be ops, finance, or support")
	}
	switch clearance {
	case "standard", "full":
	default:
		return nil, errInvalid("clearance must be standard or full")
	}
	var max int64
	if maxAmount != nil {
		if *maxAmount < 0 {
			return nil, errInvalid("max_amount must be >= 0")
		}
		max = *maxAmount
	}
	return map[string]any{
		"department": department,
		"clearance":  clearance,
		"max_amount": max,
	}, nil
}

type plainError string

func (e plainError) Error() string { return string(e) }

func errInvalid(msg string) error { return plainError(msg) }
