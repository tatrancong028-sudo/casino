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

func TestAdminOpenAPICoversChiRoutes(t *testing.T) {
	spec := openAPIAdminPaths()
	if len(spec) == 0 {
		t.Fatal("openapi.yaml parsed zero paths")
	}

	got := map[string]map[string]struct{}{}
	err := chi.Walk(testRouter(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		method = strings.ToLower(method)
		if method == "options" || method == "head" {
			return nil
		}
		route = strings.TrimSuffix(route, "/")
		if !strings.HasPrefix(route, "/v1/admin") {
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
	if len(got) == 0 {
		t.Fatal("chi registered zero /v1/admin routes")
	}

	for path, methods := range got {
		specMethods, ok := spec[path]
		if !ok {
			t.Errorf("chi route %s missing from openapi.yaml", path)
			continue
		}
		for m := range methods {
			if _, ok := specMethods[m]; !ok {
				t.Errorf("chi %s %s missing from openapi.yaml", m, path)
			}
		}
	}
	for path, methods := range spec {
		chiMethods, ok := got[path]
		if !ok {
			t.Errorf("openapi.yaml path %s has no chi route", path)
			continue
		}
		for m := range methods {
			if _, ok := chiMethods[m]; !ok {
				t.Errorf("openapi.yaml %s %s has no chi route", m, path)
			}
		}
	}
}

func TestAdminDocsServedWithoutKey(t *testing.T) {
	h := testRouter()

	req := httptest.NewRequest(http.MethodGet, "/v1/admin/docs", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("docs status %d body %s", rec.Code, rec.Body.String())
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "swagger-ui") {
		t.Fatal("docs HTML missing swagger-ui")
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/admin/openapi.yaml", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("spec status %d", rec.Code)
	}
	spec := rec.Body.String()
	if !strings.Contains(spec, "/v1/admin/wallets/credit") {
		t.Fatal("spec missing credit path")
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/admin/users/11111111-1111-1111-1111-111111111111", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("lookup without key status %d", rec.Code)
	}
}
