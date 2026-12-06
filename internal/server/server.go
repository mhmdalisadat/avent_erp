package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/avent_erp/internal/config"
	"github.com/avent_erp/internal/modules/accounts"
	"github.com/avent_erp/internal/modules/fiscal"
	"github.com/avent_erp/internal/modules/identity"
	"github.com/avent_erp/internal/modules/integrations"
	"github.com/avent_erp/internal/modules/invoicing"
	"github.com/avent_erp/internal/modules/journal"
	"github.com/avent_erp/internal/modules/ledger"
	"github.com/avent_erp/internal/modules/organization"
	"github.com/avent_erp/internal/modules/reports"
	"github.com/avent_erp/internal/modules/tafzili"
	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/avent_erp/internal/platform/httpx"
	"github.com/avent_erp/internal/platform/logx"
	"github.com/avent_erp/web"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type Server struct {
	cfg    config.Config
	db     *pgxpool.Pool
	router *chi.Mux
}

func New(cfg config.Config, pool *pgxpool.Pool) *Server {
	q := sqlc.New(pool)
	tm := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTExpiry)

	orgMod := organization.New(q, pool)
	idMod := identity.New(q, tm)
	fyMod := fiscal.New(q, orgMod.Service)
	accMod := accounts.New(q, orgMod.Service)
	tafMod := tafzili.New(q, orgMod.Service)
	jeMod := journal.New(q, pool, orgMod.Service, accMod.Service, tafMod.Service, fyMod.Service)
	ledMod := ledger.New(q, orgMod.Service)
	repMod := reports.New(q, orgMod.Service)
	invMod := invoicing.New(q, pool, orgMod.Service, fyMod.Service, jeMod.Service)
	intMod := integrations.New(q, pool, orgMod.Service, fyMod.Service, accMod.Service, tafMod.Service, invMod.Service)

	s := &Server{
		cfg:    cfg,
		db:     pool,
		router: chi.NewRouter(),
	}
	s.routes(tm, idMod, orgMod, fyMod, accMod, tafMod, jeMod, ledMod, repMod, invMod, intMod)
	return s
}

func (s *Server) Router() http.Handler {
	return s.router
}

func (s *Server) routes(
	tm *auth.TokenManager,
	id *identity.Module,
	org *organization.Module,
	fy *fiscal.Module,
	acc *accounts.Module,
	taf *tafzili.Module,
	je *journal.Module,
	led *ledger.Module,
	rep *reports.Module,
	inv *invoicing.Module,
	ig *integrations.Module,
) {
	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.RealIP)
	s.router.Use(logx.Middleware)
	s.router.Use(logx.Recoverer(httpx.WriteInternal))
	s.router.Use(middleware.Timeout(60 * time.Second))

	s.router.Get("/healthz", s.handleHealthz)
	s.mountUI()
	s.router.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))

	authMW := auth.Middleware(tm)
	authed := func(next http.Handler) http.Handler {
		return authMW(logx.EnrichUser(next))
	}
	s.router.Route("/api/v1", func(r chi.Router) {
		id.RegisterRoutes(r, authed)
		org.RegisterRoutes(r, authed)
		fy.RegisterRoutes(r, authed)
		acc.RegisterRoutes(r, authed)
		taf.RegisterRoutes(r, authed)
		je.RegisterRoutes(r, authed)
		led.RegisterRoutes(r, authed)
		rep.RegisterRoutes(r, authed)
		inv.RegisterRoutes(r, authed)
		ig.RegisterRoutes(r, authed)
	})
}

func (s *Server) mountUI() {
	ui, err := newUIAssets(web.Files)
	if err != nil {
		slog.Error("ui assets unavailable", "err", err)
		return
	}
	s.router.Get("/", ui.serveIndex)
	s.router.Get("/ui/*", ui.serveAsset)
}

// Healthz godoc
// @Summary      Health check
// @Tags         system
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      503  {object}  map[string]string
// @Router       /healthz [get]
func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	status := http.StatusOK
	body := map[string]string{
		"status": "ok",
		"db":     "ok",
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.db.Ping(ctx); err != nil {
		status = http.StatusServiceUnavailable
		body["status"] = "degraded"
		body["db"] = "down"
		httpx.WriteJSON(w, status, httpx.Envelope{
			Success:    false,
			StatusCode: status,
			Message:    httpx.Bilingual{EN: "database unavailable", FA: "پایگاه داده در دسترس نیست"},
			Data:       body,
			ErrorCode:  "DB_DOWN",
		})
		return
	}

	httpx.WriteSuccess(w, status, body,
		"healthy",
		"سرویس سالم است",
	)
}
