package httpapi

import (
	"context"
	"net/http"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/store"
)

const adminKey ctxKey = 2

func AdminFrom(ctx context.Context) (store.Admin, bool) {
	a, ok := ctx.Value(adminKey).(store.Admin)
	return a, ok
}

func (s *Server) adminIdentify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get("X-Admin-Key")
		if raw == "" || s.Store == nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid admin key")
			return
		}
		admin, err := s.Store.GetAdminByKeyHash(r.Context(), abac.HashAPIKey(raw))
		if err != nil || admin.Status != "active" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid admin key")
			return
		}
		ctx := context.WithValue(r.Context(), adminKey, admin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, action string, resource abac.Resource) bool {
	admin, ok := AdminFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "invalid admin key")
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
