package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/tatrancong028-sudo/casino/internal/config"
	"github.com/tatrancong028-sudo/casino/internal/ws"
)

func testRouter() chi.Router {
	s := &Server{
		Cfg: config.Config{
			JWTSecret:   "test-jwt",
			AdminAPIKey: "test-admin",
			CORSOrigin:  "*",
		},
		WS: &ws.Handler{},
	}
	return s.router()
}

func chiRoutes(t *testing.T, include func(method, route string) bool) map[string]map[string]struct{} {
	t.Helper()
	got := map[string]map[string]struct{}{}
	err := chi.Walk(testRouter(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		method = strings.ToLower(method)
		if method == "options" || method == "head" {
			return nil
		}
		route = strings.TrimSuffix(route, "/")
		if !include(method, route) {
			return nil
		}
		if got[route] == nil {
			got[route] = map[string]struct{}{}
		}
		got[route][method] = struct{}{}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func assertSpecMatchesChi(t *testing.T, spec map[string]map[string]struct{}, got map[string]map[string]struct{}) {
	t.Helper()
	if len(spec) == 0 {
		t.Fatal("spec parsed zero paths")
	}
	if len(got) == 0 {
		t.Fatal("chi registered zero matching routes")
	}
	for path, methods := range got {
		specMethods, ok := spec[path]
		if !ok {
			t.Errorf("chi route %s missing from OpenAPI", path)
			continue
		}
		for m := range methods {
			if _, ok := specMethods[m]; !ok {
				t.Errorf("chi %s %s missing from OpenAPI", m, path)
			}
		}
	}
	for path, methods := range spec {
		chiMethods, ok := got[path]
		if !ok {
			t.Errorf("OpenAPI path %s has no chi route", path)
			continue
		}
		for m := range methods {
			if _, ok := chiMethods[m]; !ok {
				t.Errorf("OpenAPI %s %s has no chi route", m, path)
			}
		}
	}
}

func TestAdminOpenAPICoversChiRoutes(t *testing.T) {
	assertSpecMatchesChi(t, openAPIPaths(adminOpenAPISpec), chiRoutes(t, func(_, route string) bool {
		return strings.HasPrefix(route, "/v1/admin")
	}))
}

func TestPublicOpenAPICoversChiRoutes(t *testing.T) {
	assertSpecMatchesChi(t, openAPIPaths(publicOpenAPISpec), chiRoutes(t, func(_, route string) bool {
		if route == "/healthz" {
			return true
		}
		return strings.HasPrefix(route, "/v1") && !strings.HasPrefix(route, "/v1/admin")
	}))
}

func TestDocsServedWithoutAuth(t *testing.T) {
	h := testRouter()

	cases := []struct {
		path   string
		needle string
	}{
		{"/v1/docs", "swagger-ui"},
		{"/v1/openapi.yaml", "/v1/auth/telegram"},
		{"/v1/admin/docs", "swagger-ui"},
		{"/v1/admin/openapi.yaml", "/v1/admin/wallets/credit"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d body %s", tc.path, rec.Code, rec.Body.String())
		}
		body, _ := io.ReadAll(rec.Body)
		if !strings.Contains(string(body), tc.needle) {
			t.Fatalf("%s missing %q", tc.path, tc.needle)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/v1/me without token status %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/admin/users/11111111-1111-1111-1111-111111111111", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin lookup without key status %d", rec.Code)
	}
}
