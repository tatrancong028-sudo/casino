package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/tatrancong028-sudo/casino/internal/auth"
	"github.com/tatrancong028-sudo/casino/internal/config"
	"github.com/tatrancong028-sudo/casino/internal/ws"
)

func adminTestServer() *Server {
	return &Server{Cfg: config.Config{JWTSecret: "test-jwt"}, WS: &ws.Handler{}}
}

func TestAdminLoginRequiresBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/auth/login", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	adminTestServer().Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestAdminLoginWithoutStoreUnauthorized(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/auth/login", strings.NewReader(`{"username":"bootstrap","password":"dev-admin-password"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	adminTestServer().Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestAdminLogoutClearsCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/v1/admin/auth/logout", nil)
	rec := httptest.NewRecorder()
	adminTestServer().Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	found := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.AdminCookieName && c.MaxAge < 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected admin_session cookie cleared")
	}
}

func TestPlayerBearerRejectedOnAdmin(t *testing.T) {
	tok, err := auth.Sign("test-jwt", uuid.MustParse("11111111-1111-1111-1111-111111111111"), 99, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/admin/me", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	adminTestServer().Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("player jwt on admin status %d body %s", rec.Code, rec.Body.String())
	}
}
