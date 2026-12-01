package httpapi

import (
	"net/http"
	"time"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Username == "" || body.Password == "" {
		writeError(w, http.StatusBadRequest, "invalid_body", "username and password required")
		return
	}
	if s.Store == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	admin, err := s.Store.GetAdminByUsername(r.Context(), body.Username)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	if admin.Status != "active" || auth.CheckPassword(admin.PasswordHash, body.Password) != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return
	}
	token, err := auth.SignAdmin(s.Cfg.JWTSecret, admin.ID, admin.Username, time.Now())
	if err != nil {
		writeErr(w, err)
		return
	}
	s.setAdminCookie(w, token, 12*time.Hour)
	admin.PasswordHash = ""
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"admin": publicAdmin(admin),
	})
}

func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	s.clearAdminCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) adminCreateAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.authorize(w, r, abac.ActionAdminManage, nil) {
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		Department  string `json:"department"`
		Clearance   string `json:"clearance"`
		MaxAmount   *int64 `json:"max_amount"`
		// Legacy free-form attrs still accepted if department/clearance omitted.
		Attrs map[string]any `json:"attrs"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Username == "" {
		writeError(w, http.StatusBadRequest, "invalid_body", "username and password required")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error())
		return
	}
	attrs := body.Attrs
	if body.Department != "" || body.Clearance != "" || body.MaxAmount != nil {
		attrs, err = normalizeStaffAttrs(body.Department, body.Clearance, body.MaxAmount)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_body", err.Error())
			return
		}
	}
	if attrs == nil {
		attrs = map[string]any{}
	}
	admin, err := s.Store.InsertAdmin(r.Context(), store.Admin{
		Username:     body.Username,
		PasswordHash: hash,
		DisplayName:  body.DisplayName,
		Status:       "active",
		Attrs:        attrs,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, publicAdmin(admin))
}

func publicAdmin(a store.Admin) map[string]any {
	return map[string]any{
		"id":           a.ID,
		"username":     a.Username,
		"display_name": a.DisplayName,
		"status":       a.Status,
		"attrs":        a.Attrs,
	}
}
