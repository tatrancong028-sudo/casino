package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

const adminKey ctxKey = 2

func AdminFrom(ctx context.Context) (store.Admin, bool) {
	a, ok := ctx.Value(adminKey).(store.Admin)
	return a, ok
}

func adminTokenFrom(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	c, err := r.Cookie(auth.AdminCookieName)
	if err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) adminIdentify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := adminTokenFrom(r)
		if raw == "" || s.Store == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
			return
		}
		claims, err := auth.ParseAdmin(s.Cfg.JWTSecret, raw)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
			return
		}
		admin, err := s.Store.GetAdmin(r.Context(), claims.AdminID)
		if err != nil || admin.Status != "active" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
			return
		}
		ctx := context.WithValue(r.Context(), adminKey, admin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, action string, resource abac.Resource) bool {
	admin, ok := AdminFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")
		return false
	}
	if resource == nil {
		resource = abac.Resource{}
	}
	req := abac.Request{
		Subject:  admin.Subject(),
		Action:   action,
		Resource: resource,
		Env: abac.Environment{
			"path":   r.URL.Path,
			"method": r.Method,
		},
	}
	var d abac.Decision
	if s.ABAC != nil {
		d = s.ABAC.Decide(req)
	} else {
		d = abac.Evaluate(abac.DefaultPolicies(), req)
	}
	if s.Store != nil {
		s.Store.InsertAdminAudit(r.Context(), admin.ID, action, d.Effect, d.PolicyName, d.Reason, resource)
	}
	if !d.Allowed() {
		writeError(w, http.StatusForbidden, "forbidden", d.Reason)
		return false
	}
	return true
}

func (s *Server) setAdminCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.AdminCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false,
	})
}

func (s *Server) clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.AdminCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
