package identity

import (
	"net/http"

	"github.com/avent_erp/internal/platform/auth"
	"github.com/avent_erp/internal/platform/db/sqlc"
	"github.com/go-chi/chi/v5"
)

type Module struct {
	Handler *Handler
	Service *Service
}

func New(q *sqlc.Queries, tm *auth.TokenManager) *Module {
	svc := NewService(q, tm)
	return &Module{
		Service: svc,
		Handler: &Handler{service: svc},
	}
}

func (m *Module) RegisterRoutes(r chi.Router, authMW func(http.Handler) http.Handler) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/register", m.Handler.register)
		r.Post("/login", m.Handler.login)
		r.With(authMW).Get("/me", m.Handler.me)
	})
}
