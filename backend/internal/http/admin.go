package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

func (s *Server) adminCredit(w http.ResponseWriter, r *http.Request) {
	s.adminMoney(w, r, true)
}

func (s *Server) adminDebit(w http.ResponseWriter, r *http.Request) {
	s.adminMoney(w, r, false)
}

func (s *Server) adminMoney(w http.ResponseWriter, r *http.Request, credit bool) {
	var body struct {
		UserID    uuid.UUID `json:"user_id"`
		Amount    int64     `json:"amount"`
		RequestID uuid.UUID `json:"request_id"`
		Note      string    `json:"note"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "invalid json")
		return
	}
	if body.UserID == uuid.Nil || body.RequestID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "user_id and request_id required")
		return
	}
	if body.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_amount", "amount must be positive")
		return
	}
	action := abac.ActionWalletDebit
	if credit {
		action = abac.ActionWalletCredit
	}
	if !s.authorize(w, r, action, abac.Resource{"amount": body.Amount, "user_id": body.UserID.String()}) {
		return
	}
	var (
		entry store.LedgerEntry
		dup   bool
		err   error
	)
	if credit {
		entry, dup, err = s.Wallet.Credit(r.Context(), body.UserID, body.Amount, body.RequestID, body.Note)
	} else {
		entry, dup, err = s.Wallet.Debit(r.Context(), body.UserID, body.Amount, body.RequestID, body.Note)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	if s.Hub != nil {
		s.Hub.Send(body.UserID, "balance", map[string]any{"balance": entry.BalanceAfter})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ledger":    entry,
		"duplicate": dup,
	})
}

func (s *Server) adminGetUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid user id")
		return
	}
	if !s.authorize(w, r, abac.ActionUserRead, abac.Resource{"user_id": id.String()}) {
		return
	}
	s.writeAdminUser(w, r, id)
}

func (s *Server) adminFindUser(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("telegram_user_id")
	if raw == "" {
		writeError(w, http.StatusBadRequest, "invalid_query", "telegram_user_id required")
		return
	}
	tgID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "invalid telegram_user_id")
		return
	}
	if !s.authorize(w, r, abac.ActionUserRead, abac.Resource{"telegram_user_id": tgID}) {
		return
	}
	user, err := s.Store.GetUserByTelegram(r.Context(), tgID)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.writeAdminUser(w, r, user.ID)
}

func (s *Server) writeAdminUser(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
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

func (s *Server) adminLock(w http.ResponseWriter, r *http.Request) {
	s.adminSetStatus(w, r, "locked")
}

func (s *Server) adminUnlock(w http.ResponseWriter, r *http.Request) {
	s.adminSetStatus(w, r, "active")
}

func (s *Server) adminSetStatus(w http.ResponseWriter, r *http.Request, status string) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid user id")
		return
	}
	var body struct {
		RequestID uuid.UUID `json:"request_id"`
	}
	_ = decodeJSON(r, &body)
	action := abac.ActionUserLock
	if status == "active" {
		action = abac.ActionUserUnlock
	}
	if !s.authorize(w, r, action, abac.Resource{"user_id": id.String()}) {
		return
	}
	user, err := s.Store.SetUserStatus(r.Context(), id, status)
	if err != nil {
		writeErr(w, err)
		return
	}
	wal, _ := s.Store.GetWallet(r.Context(), id)
	writeJSON(w, http.StatusOK, publicUser(user, wal.Balance))
}

func (s *Server) adminUserLedger(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid user id")
		return
	}
	if !s.authorize(w, r, abac.ActionLedgerRead, abac.Resource{"user_id": id.String()}) {
		return
	}
	s.writeLedger(w, r, id)
}

func (s *Server) adminGetRound(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid round id")
		return
	}
	if !s.authorize(w, r, abac.ActionRoundRead, abac.Resource{"round_id": id.String()}) {
		return
	}
	round, err := s.Store.GetRound(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	bets, err := s.Store.ListBetsForRound(r.Context(), nil, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"round": round, "bets": bets})
}

func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminRead, nil) {
		return
	}
	admin, _ := AdminFrom(r.Context())
	writeJSON(w, http.StatusOK, publicAdmin(admin))
}

func (s *Server) adminListPolicies(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminRead, nil) {
		return
	}
	policies := abac.DefaultPolicies()
	if s.ABAC != nil {
		policies = s.ABAC.Policies()
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": policies})
}

func (s *Server) adminListAdmins(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	items, err := s.Store.ListAdmins(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, a := range items {
		out = append(out, publicAdmin(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"admins": out})
}

func (s *Server) adminCreateAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	var body struct {
		Name  string         `json:"name"`
		Attrs map[string]any `json:"attrs"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeError(w, http.StatusBadRequest, "invalid_body", "name required")
		return
	}
	if body.Attrs == nil {
		body.Attrs = map[string]any{}
	}
	key, err := abac.NewAPIKey()
	if err != nil {
		writeErr(w, err)
		return
	}
	admin, err := s.Store.InsertAdmin(r.Context(), store.Admin{
		Name:    body.Name,
		KeyHash: abac.HashAPIKey(key),
		Status:  "active",
		Attrs:   body.Attrs,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	out := publicAdmin(admin)
	out["api_key"] = key
	writeJSON(w, http.StatusOK, out)
}

func publicAdmin(a store.Admin) map[string]any {
	return map[string]any{
		"id":     a.ID,
		"name":   a.Name,
		"status": a.Status,
		"attrs":  a.Attrs,
	}
}
