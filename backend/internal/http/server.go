package httpapi

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/config"
	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/game/slot"
	"github.com/tatrancong028-sudo/casino/internal/store"
	"github.com/tatrancong028-sudo/casino/internal/wallet"
	"github.com/tatrancong028-sudo/casino/internal/ws"
)

type Server struct {
	Cfg    config.Config
	Store  *store.Store
	Wallet *wallet.Service
	Engine *game.Engine
	ABAC   *abac.Engine
	Slot   *slot.Service
	Hub    *ws.Hub
	WS     *ws.Handler
}

func (s *Server) Handler() http.Handler {
	return s.router()
}

func (s *Server) router() chi.Router {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/ws" {
				next.ServeHTTP(w, r)
				return
			}
			middleware.Timeout(30*time.Second)(next).ServeHTTP(w, r)
		})
	})
	r.Use(s.cors())

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if err := s.Store.Pool.Ping(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "unhealthy", "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})

	r.Route("/v1", func(r chi.Router) {
		r.Get("/docs", s.publicDocs)
		r.Get("/openapi.yaml", s.publicOpenAPI)
		r.Post("/auth/telegram", s.postTelegramAuth)
		r.Get("/ws", s.WS.ServeHTTP)

		r.Group(func(r chi.Router) {
			r.Use(jwtAuth(s.Cfg.JWTSecret))
			r.Get("/me", s.getMe)
			r.Get("/me/ledger", s.getMyLedger)
			r.Get("/rooms", s.getRooms)
			r.Get("/rooms/{id}/rounds", s.getRoomRounds)
			r.Post("/games/slot/spin", s.postSlotSpin)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Get("/docs", s.adminDocs)
			r.Get("/openapi.yaml", s.adminOpenAPI)
			r.Post("/auth/login", s.adminLogin)
			r.Post("/auth/logout", s.adminLogout)
			r.Group(func(r chi.Router) {
				r.Use(s.adminIdentify)
				r.Get("/me", s.adminMe)
				r.Get("/policies", s.adminListPolicies)
				r.Get("/admins", s.adminListAdmins)
				r.Post("/admins", s.adminCreateAdmin)
				r.Post("/admins/{id}/disable", s.adminDisableAdmin)
				r.Post("/admins/{id}/attrs", s.adminUpdateAdminAttrs)
				r.Post("/admins/{id}/password", s.adminResetAdminPassword)
				r.Post("/wallets/credit", s.adminCredit)
				r.Post("/wallets/debit", s.adminDebit)
				r.Get("/stats/wallets", s.adminWalletStats)
				r.Get("/users/{id}", s.adminGetUser)
				r.Get("/users", s.adminFindUser)
				r.Post("/users/{id}/lock", s.adminLock)
				r.Post("/users/{id}/unlock", s.adminUnlock)
				r.Get("/users/{id}/ledger", s.adminUserLedger)
				r.Get("/rooms", s.adminListRooms)
				r.Get("/rooms/{id}/rounds", s.adminListRoomRounds)
				r.Get("/rounds/{id}", s.adminGetRound)
				r.Post("/rounds/{id}/void", s.adminVoidRound)
				r.Get("/audit", s.adminListAudit)
			})
		})
	})
	return r
}

func (s *Server) cors() func(http.Handler) http.Handler {
	origins := []string{s.Cfg.CORSOrigin}
	if s.Cfg.CORSOrigin == "*" || s.Cfg.CORSOrigin == "" {
		origins = []string{"*"}
	}
	return cors.Handler(cors.Options{
		AllowedOrigins:   origins,
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: s.Cfg.CORSOrigin != "*" && s.Cfg.CORSOrigin != "",
		MaxAge:           300,
	})
}
